// Renders the App against an in-memory backend, for tests.
import { type ConnectRouter, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { MantineProvider } from "@mantine/core";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, useLocation, useNavigate } from "react-router";
import { App } from "./App";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { theme } from "./theme";
import { WIDE } from "./useWide";

// The Mantine provider for a render. "test" turns off transitions and portals.
export function Theme({ children }: { children: ReactNode }) {
  return (
    <MantineProvider theme={theme} defaultColorScheme="auto" env="test">
      {children}
    </MantineProvider>
  );
}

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
    { wrapper: Theme },
  );
}

// Makes the window wide, as on a desktop. Returns a function that undoes it.
export function wideScreen() {
  const narrow = window.matchMedia;
  window.matchMedia = (query) => ({ ...narrow(query), matches: query === WIDE });
  return () => {
    window.matchMedia = narrow;
  };
}
