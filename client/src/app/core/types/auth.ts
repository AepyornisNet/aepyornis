export const AUTH_LOGIN_URL = '/api/v2/auth/signin';
export const AUTH_REFRESH_URL = '/api/v2/auth/refresh';
export const AUTH_REGISTER_URL = '/api/v2/auth/register';
export const AUTH_LOGOUT_URL = '/api/v2/auth/signout';

export type SignInRequest = {
  email: string;
  password: string;
};

export type RegisterRequest = {
  email: string;
  username?: string;
  password: string;
  name?: string;
  language?: string;
};

export type AuthSession = {
  id: string;
  client_id?: string;
  client_name: string;
  device_name: string;
  user_agent: string;
  ip_address: string;
  scope: string;
  last_used_at: string;
  expires_at: string;
  created_at: string;
  is_current: boolean;
};

export type FediverseStartRequest = {
  handle_or_domain: string;
  return_url?: string;
  link_account?: boolean;
};

export type FediverseStartResponse = {
  authorize_url: string;
};

export type OAuthClientInfo = {
  client_id: string;
  client_name: string;
  client_uri?: string;
  redirect_uris: string[];
  scopes: string;
};

export type OAuthAuthorizeApproveRequest = {
  client_id: string;
  redirect_uri: string;
  scope: string;
  state: string;
  code_challenge: string;
  code_challenge_method: string;
};

export type OAuthAuthorizeApproveResponse = {
  redirect_to: string;
};
