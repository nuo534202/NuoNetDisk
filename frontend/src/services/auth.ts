import { api } from "./api";
import type { User, AuthTokenResponse, LoginSession } from "../types";

export const authService = {
  register: (email: string, password: string) =>
    api.publicPost<User>("/auth/register", { email, password }),

  login: (email: string, password: string) =>
    api.publicPost<AuthTokenResponse>("/auth/login", { email, password }),

  refresh: (refreshToken: string) =>
    api.publicPost<AuthTokenResponse>("/auth/refresh", { refresh_token: refreshToken }),

  logout: () => api.post<void>("/auth/logout"),
  sessions: () => api.get<LoginSession[]>("/auth/sessions"),
  revokeSession: (id: string) => api.del<void>(`/auth/sessions/${id}`),
  revokeAllSessions: () => api.del<void>("/auth/sessions"),
  changePassword: (current: string, next: string) =>
    api.post<void>("/auth/password", { current_password: current, new_password: next }),

  getMe: () => api.get<User>("/user/me"),
};
