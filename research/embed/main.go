// Command embedbench measures bge-small-en-v1.5 on the hugot pure-Go backend.
// It is throwaway research code. Build it with CGO_ENABLED=0.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gomlx/go-huggingface/tokenizers/api"
	"github.com/gomlx/go-huggingface/tokenizers/hftokenizer"
	"github.com/knights-analytics/hugot"
)

const maxTokens = 512

var start = time.Now()

type doc struct {
	Title      string `json:"title"`
	Department string `json:"department"`
	Text       string `json:"description"`
}

func (d doc) input() string { return d.Title + "\n" + d.Department + "\n" + d.Text }

func main() {
	model := flag.String("model", "", "model directory")
	data := flag.String("data", "", "JSON lines file of {title, department, description}")
	mode := flag.String("mode", "cold", "cold | bench | sanity | tokens | notrunc")
	n := flag.Int("n", 500, "number of documents")
	batch := flag.Int("batch", 1, "batch size")
	flag.Parse()
	ctx := context.Background()

	tkBytes, err := os.ReadFile(filepath.Join(*model, "tokenizer.json"))
	check(err)
	tk, err := hftokenizer.NewFromContent(nil, tkBytes)
	check(err)
	check(tk.With(api.EncodeOptions{AddSpecialTokens: true, IncludeSpans: true}))

	docs := corpus(*data, *n)
	if *mode == "tokens" {
		tokenStats(tk, docs)
		return
	}

	loadStart := time.Now()
	session, err := hugot.NewGoSession(ctx)
	check(err)
	defer session.Destroy()
	p, err := hugot.NewPipeline(session, hugot.FeatureExtractionConfig{
		ModelPath: *model, Name: "bge", OnnxFilename: "onnx/model.onnx",
	})
	check(err)
	load := time.Since(loadStart)

	// bge pools on the first ([CLS]) token. The hugot pipeline mean-pools,
	// so take the raw hidden states instead.
	embed := func(texts []string) [][]float32 {
		out, err := p.RunRaw(ctx, texts)
		check(err)
		vecs := make([][]float32, len(texts))
		for i := range vecs {
			vecs[i] = normalize(out.HiddenStates[i][0])
		}
		return vecs
	}

	switch *mode {
	case "notrunc":
		long := strings.Repeat("software engineer ", 600)
		out, err := p.RunRaw(ctx, []string{long})
		check(err)
		fmt.Printf("sequence length given to the model: %d (tokens in text: %d)\n", len(out.HiddenStates[0]), len(tk.EncodeWithAnnotations(long).IDs))
		fmt.Printf("1200-word input without truncation by the caller: err=%.300v\n", err)
	case "cold":
		t := time.Now()
		v := embed([]string{truncate(tk, docs[0].input())})
		fmt.Printf("load_s=%.3f first_embed_s=%.3f since_main_s=%.3f dim=%d\n",
			load.Seconds(), time.Since(t).Seconds(), time.Since(start).Seconds(), len(v[0]))
	case "bench":
		t := time.Now()
		var texts []string
		for _, d := range docs {
			texts = append(texts, truncate(tk, d.input()))
		}
		tokTime := time.Since(t)
		embed(texts[:*batch]) // warm up
		t = time.Now()
		done := 0
		for chunk := range slices.Chunk(texts, *batch) {
			embed(chunk)
			done += len(chunk)
			if done%(*batch*25) == 0 {
				fmt.Fprintf(os.Stderr, "%d/%d %.2f docs/s\n", done, len(texts), float64(done)/time.Since(t).Seconds())
			}
		}
		el := time.Since(t).Seconds()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		fmt.Printf("docs=%d batch=%d procs=%d truncate_s=%.1f embed_s=%.1f docs_per_s=%.3f go_sys_mib=%d\n",
			done, *batch, runtime.GOMAXPROCS(0), tokTime.Seconds(), el, float64(done)/el, m.Sys>>20)
	case "sanity":
		sanity(tk, embed, docs)
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// truncate cuts text so that it encodes to at most maxTokens tokens, with
// [CLS] and [SEP] included. The hugot Go tokenizer does not truncate.
func truncate(tk *hftokenizer.Tokenizer, text string) string {
	for {
		enc := tk.EncodeWithAnnotations(text)
		if len(enc.IDs) <= maxTokens {
			return text
		}
		// Index 0 is [CLS], so index maxTokens-2 is the last token that fits.
		end := enc.Spans[maxTokens-2].End
		if end <= 0 || end >= len(text) {
			end = len(text) * 9 / 10
		}
		text = strings.ToValidUTF8(text[:end], "")
	}
}

// corpus reads the postings and pads them to n with variants. A variant keeps
// the title and department and shuffles the paragraphs of the description.
func corpus(path string, n int) []doc {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	var docs []doc
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<24)
	for s.Scan() {
		var d doc
		check(json.Unmarshal(s.Bytes(), &d))
		docs = append(docs, d)
	}
	check(s.Err())
	r := rand.New(rand.NewPCG(1, 2))
	for i, real := 0, len(docs); len(docs) < n; i++ {
		d := docs[i%real]
		parts := strings.Split(d.Text, "\n")
		r.Shuffle(len(parts), func(a, b int) { parts[a], parts[b] = parts[b], parts[a] })
		d.Text = strings.Join(parts, "\n")
		docs = append(docs, d)
	}
	// Shuffle so that any prefix is a fair sample.
	r.Shuffle(len(docs), func(a, b int) { docs[a], docs[b] = docs[b], docs[a] })
	return docs[:n]
}

func tokenStats(tk *hftokenizer.Tokenizer, docs []doc) {
	var counts []int
	var over int
	var kept float64
	for _, d := range docs {
		text := d.input()
		c := len(tk.EncodeWithAnnotations(text).IDs)
		counts = append(counts, c)
		if c > maxTokens {
			over++
		}
		cut := truncate(tk, text)
		if got := len(tk.EncodeWithAnnotations(cut).IDs); got > maxTokens {
			log.Fatalf("truncation failed: %d tokens", got)
		}
		kept += float64(len(cut)) / float64(len(text))
	}
	slices.Sort(counts)
	fmt.Printf("docs=%d tokens min=%d median=%d p90=%d max=%d over_512=%d mean_chars_kept=%.2f\n",
		len(counts), counts[0], counts[len(counts)/2], counts[len(counts)*9/10], counts[len(counts)-1], over, kept/float64(len(counts)))
	// Tokens of the text that all descriptions start with (company boilerplate).
	prefix := docs[0].Text
	for _, d := range docs {
		for !strings.HasPrefix(d.Text, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	fmt.Printf("tokens shared at the start of every description=%d\n", len(tk.EncodeWithAnnotations(strings.ToValidUTF8(prefix, "")).IDs))
}

// Hand-written postings in four role groups, three in each.
var roles = [][]string{
	{
		"Backend Engineer\nEngineering\nBuild APIs and services in Go. Design PostgreSQL schemas, run them on Kubernetes and share the on-call rota.",
		"Senior Server Developer\nPlatform\nYou will write distributed systems in Go and Rust, tune database queries and operate microservices in production.",
		"Software Engineer, Infrastructure APIs\nTechnology\nDevelop REST and gRPC endpoints, improve reliability and scale our storage layer.",
	},
	{
		"Registered Nurse\nClinical\nProvide bedside care on a medical ward, give medication, record observations and support patients and families.",
		"Staff Nurse, Intensive Care\nHealthcare\nMonitor critically ill patients, manage ventilators and work rotating shifts with the clinical team.",
		"Community Nurse\nPatient Services\nVisit patients at home, dress wounds, review care plans and work with local doctors.",
	},
	{
		"Account Executive\nSales\nOwn a sales quota, prospect new enterprise customers, run demonstrations and close annual contracts.",
		"Business Development Representative\nRevenue\nQualify inbound leads, send outreach and book meetings for the sales team.",
		"Regional Sales Manager\nCommercial\nLead a team of sellers, forecast pipeline and grow revenue in your territory.",
	},
	{
		"Pastry Chef\nKitchen\nPrepare breads, desserts and viennoiserie, order ingredients and keep food hygiene standards.",
		"Line Cook\nHospitality\nCook dishes to order on the grill station, prepare ingredients and clean the kitchen.",
		"Head Chef\nFood and Beverage\nWrite seasonal menus, control food costs and lead the restaurant kitchen brigade.",
	},
}

func sanity(tk *hftokenizer.Tokenizer, embed func([]string) [][]float32, docs []doc) {
	var vecs [][]float32
	var group []int
	for g, texts := range roles {
		for _, t := range texts {
			vecs = append(vecs, embed([]string{t})[0])
			group = append(group, g)
		}
	}
	report("hand-written (same role group vs other group)", vecs, func(i, j int) bool { return group[i] == group[j] })

	// Batching pads the short documents; the vectors must not change.
	b := embed([]string{roles[0][0], strings.Repeat(roles[1][0]+" ", 5)})
	fmt.Printf("batch of 2 (padded) against single: cosine=%.6f\n", dot(b[0], vecs[0]))

	var real [][]float32
	var dept []string
	for _, d := range docs {
		real = append(real, embed([]string{truncate(tk, d.input())})[0])
		dept = append(dept, d.Department)
	}
	same := func(i, j int) bool { return dept[i] == dept[j] }
	report(fmt.Sprintf("%d real postings (same department vs other)", len(docs)), real, same)
	hit := 0
	for i := range real {
		best, bi := float32(-2), 0
		for j := range real {
			if i != j {
				if s := dot(real[i], real[j]); s > best {
					best, bi = s, j
				}
			}
		}
		if same(i, bi) {
			hit++
		}
	}
	fmt.Printf("nearest neighbour has the same department: %d of %d\n", hit, len(real))
}

func report(name string, vecs [][]float32, same func(i, j int) bool) {
	var in, out []float64
	for i := range vecs {
		for j := i + 1; j < len(vecs); j++ {
			if s := float64(dot(vecs[i], vecs[j])); same(i, j) {
				in = append(in, s)
			} else {
				out = append(out, s)
			}
		}
	}
	slices.Sort(in)
	slices.Sort(out)
	// AUC: the chance that a random "same" pair scores above a random "other" pair.
	wins := 0
	for _, a := range in {
		k, _ := slices.BinarySearch(out, a)
		wins += k
	}
	mean := func(x []float64) (s float64) {
		for _, v := range x {
			s += v
		}
		return s / float64(len(x))
	}
	fmt.Printf("%s: same mean=%.3f min=%.3f | other mean=%.3f max=%.3f | auc=%.3f\n",
		name, mean(in), in[0], mean(out), out[len(out)-1], float64(wins)/float64(len(in)*len(out)))
}

func normalize(v []float32) []float32 {
	n := float32(math.Sqrt(float64(dot(v, v))))
	out := make([]float32, len(v))
	for i := range v {
		out[i] = v[i] / n
	}
	return out
}

func dot(a, b []float32) (s float32) {
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
