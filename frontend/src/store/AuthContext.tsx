import { useState, useEffect, useCallback, type ReactNode } from "react";
import type { User } from "../types";
import { authService } from "../services/auth";
import {
  setAuthTokens,
  clearAuthTokens,
  setOnUnauthorized,
} from "../services/api";
import { AuthContext } from "./useAuth";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(() => {
    const token = sessionStorage.getItem("access_token");
    const refresh = sessionStorage.getItem("refresh_token");
    return !!(token && refresh);
  });

  const handleUnauthorized = useCallback(() => {
    setUser(null);
    clearAuthTokens();
  }, []);

  useEffect(() => {
    setOnUnauthorized(handleUnauthorized);
  }, [handleUnauthorized]);

  useEffect(() => {
    const token = sessionStorage.getItem("access_token");
    const refresh = sessionStorage.getItem("refresh_token");
    if (!token || !refresh) return;
    setAuthTokens(token, refresh);
    let active = true;
    authService.getMe().then(
      current => { if (active) setUser(current); },
      () => { if (active) clearAuthTokens(); },
    ).finally(() => { if (active) setIsLoading(false); });
    return () => { active = false; };
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    const response = await authService.login(email, password);
    setAuthTokens(response.access_token, response.refresh_token);
    const me = await authService.getMe();
    setUser(me);
  }, []);

  const register = useCallback(async (email: string, password: string) => {
    await authService.register(email, password);
  }, []);

  const logout = useCallback(async () => {
    try {
      if (sessionStorage.getItem("refresh_token")) {
        await authService.logout();
      }
    } catch {
      // Ignore logout errors
    }
    handleUnauthorized();
  }, [handleUnauthorized]);

  const updateUser = useCallback((updated: User) => {
    setUser(updated);
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user,
        isLoading,
        isAuthenticated: !!user,
        login,
        register,
        logout,
        updateUser,
        endSession: handleUnauthorized,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}
