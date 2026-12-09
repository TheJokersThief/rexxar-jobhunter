// Renders the App against an in-memory backend, for tests.
import { type ConnectRouter, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { MemoryRouter, useLocation, useNavigate } from "react-router";
import { App } from "./App";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";

// The place that the router shows, and its back button.
export const browser = { location: "", back: () => {} };

function Probe() {
  const { pathname, search } = useLocation();
  const navigate = useNavigate();
  browser.location = pathname + search;
  browser.back = () => void navigate(-1);
  return null;
}

export function renderRoute(path: string, routes: (router: ConnectRouter) => void) {
  const transport = createRouterTransport((router) => {
    router.service(SystemService, { getStatus: () => ({}) });
    routes(router);
  });
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[path]}>
          <App />
          <Probe />
        </MemoryRouter>
      </QueryClientProvider>
    </TransportProvider>,
  );
}
