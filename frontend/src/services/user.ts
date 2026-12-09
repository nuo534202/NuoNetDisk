import { api } from "./api";
import type { User } from "../types";

export const userService = {
  getMe: () => api.get<User>("/user/me"),

  updateMe: (data: {
    display_name?: string;
    bio?: string;
    gender?: string;
  }) => api.patch<User>("/user/me", data),

  uploadAvatar: (file: File) => {
    const formData = new FormData();
    formData.append("avatar", file);
    return api.upload<User>("/user/me/avatar", formData);
  },
};
