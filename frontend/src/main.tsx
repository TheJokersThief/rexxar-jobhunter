import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

const client = createClient(SystemService, createConnectTransport({ baseUrl: "/" }));

const root = document.getElementById("root");
if (!root) {
  throw new Error("index.html has no #root element");
}
createRoot(root).render(
  <StrictMode>
    <App client={client} />
  </StrictMode>,
);
