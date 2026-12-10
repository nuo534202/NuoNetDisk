import { describe, expect, it } from "vitest";
import { clearAuthTokens, setAuthTokens } from "../services/api";
import { teamService } from "../services/team";
import type { TeamFolderPermissions, TeamSpace } from "../types";

describe("team spaces", () => {
  it("builds authenticated team download and preview URLs", () => {
    setAuthTokens("team-access-token", "team-refresh-token");
    const download = new URL(teamService.downloadUrl("space-1", "file-1"));
    const preview = new URL(teamService.previewUrl("space-1", "file-1"));

    expect(download.pathname).toBe(
      "/api/v1/team-spaces/space-1/files/file-1/download",
    );
    expect(preview.pathname).toBe(
      "/api/v1/team-spaces/space-1/files/file-1/preview",
    );
    expect(download.searchParams.get("token")).toBe("team-access-token");
    expect(preview.searchParams.get("token")).toBe("team-access-token");
    clearAuthTokens();
  });

  it("models inherited and overridden folder permissions", () => {
    const inherited: TeamFolderPermissions = {
      inherit_permissions: true,
      members: [],
    };
    const restricted: TeamFolderPermissions = {
      inherit_permissions: false,
      members: [{ user_id: "member-1", role: "viewer" }],
    };

    expect(inherited.members).toHaveLength(0);
    expect(restricted.members[0]?.role).toBe("viewer");
  });

  it("uses the space role in the owner-facing DTO", () => {
    const space: TeamSpace = {
      id: "space-1",
      name: "Engineering",
      description: "Shared documents",
      owner_user_id: "owner-1",
      root_folder_id: "folder-1",
      role: "owner",
      is_deleted: false,
      created_at: "2026-12-10T00:00:00.000Z",
      updated_at: "2026-12-10T00:00:00.000Z",
    };

    expect(space.role).toBe("owner");
    expect(space.root_folder_id).toBe("folder-1");
  });
});
