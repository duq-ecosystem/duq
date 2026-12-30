import { createClient, type Interceptor, type Transport } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { ClientService } from './gen/duq/client/v1/client_pb';
import { webApp } from './telegram';

export function authInterceptor(): Interceptor {
  return (next) => async (req) => {
    const initData = webApp()?.initData ?? '';
    req.header.set('Authorization', `tma ${initData}`);
    return next(req);
  };
}

export function makeTransport(): Transport {
  return createConnectTransport({
    baseUrl: '/',
    interceptors: [authInterceptor()],
  });
}

export function makeClient(transport: Transport = makeTransport()) {
  return createClient(ClientService, transport);
}

export type Client = ReturnType<typeof makeClient>;

export function connectConnector(client: Client, server: string, addAccount = false) {
  return client.connect({ server, addAccount });
}

export function removeConnector(client: Client, connector: string, account = '') {
  return client.removeConnector({ connector, account });
}
