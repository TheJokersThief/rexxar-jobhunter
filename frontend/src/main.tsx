import { TransportProvider } from "@connectrpc/connect-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import { MantineProvider } from "@mantine/core";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { App } from "./App";
import { createAccess } from "./accessToken";
// Before index.css, so that the application styles win.
import "@mantine/core/styles.css";
import "./index.css";
import { TokenGate } from "./TokenGate";
import { theme } from "./theme";
import { adoptThemeCss } from "./themeCss";

adoptThemeCss();
const access = createAccess();
const transport = createConnectTransport({ baseUrl: "/", interceptors: [access.interceptor] });
const queryClient = new QueryClient({ defaultOptions: { queries: { retry: 1 } } });

const root = document.getElementById("root");
if (!root) {
  throw new Error("index.html has no #root element");
}
createRoot(root).render(
  <StrictMode>
    <MantineProvider
      theme={theme}
      defaultColorScheme="auto"
      // The server blocks inline styles. adoptThemeCss gives the variables.
      withCssVariables={false}
      withGlobalClasses={false}
    >
      <TransportProvider transport={transport}>
        <QueryClientProvider client={queryClient}>
          <BrowserRouter>
            <TokenGate access={access}>
              <App />
            </TokenGate>
          </BrowserRouter>
        </QueryClientProvider>
      </TransportProvider>
    </MantineProvider>
  </StrictMode>,
);
