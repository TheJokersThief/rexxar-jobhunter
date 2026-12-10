import { useQuery } from "@connectrpc/connect-query";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

// Whether the server has embeddings on. Without them there are no stars, no
// similar Jobs and no similarity Rule. It is false until the server answers.
export function useEmbeddings() {
  return useQuery(SystemService.method.getStatus).data?.embeddingsEnabled === true;
}
