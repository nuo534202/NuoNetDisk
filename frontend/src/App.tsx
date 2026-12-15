import {
  BrowserRouter,
  Routes,
  Route,
  Navigate,
  useParams,
  useNavigate,
} from "react-router-dom";
import { AuthProvider } from "./store/AuthContext";
import { useAuth } from "./store/useAuth";
import { folderService } from "./services/folders";
import LoginPage from "./pages/LoginPage";
import RegisterPage from "./pages/RegisterPage";
import DashboardPage from "./pages/DashboardPage";
import ProfilePage from "./pages/ProfilePage";
import ActivityPage from "./pages/ActivityPage";
import AdminStoragePage from "./pages/AdminStoragePage";
import DriveShortcutsPage from "./pages/DriveShortcutsPage";
import FileVersionsPage from "./pages/FileVersionsPage";
import SecurityPage from "./pages/SecurityPage";
import MediaLibraryPage from "./pages/MediaLibraryPage";
import StorageInsightsPage from "./pages/StorageInsightsPage";
import UploadRequestsPage from "./pages/UploadRequestsPage";
import TeamSpacesPage from "./pages/TeamSpacesPage";
import TeamSpacePage from "./pages/TeamSpacePage";
import TeamMembersPage from "./pages/TeamMembersPage";
import TeamFolderPermissionsPage from "./pages/TeamFolderPermissionsPage";
import TeamFileVersionsPage from "./pages/TeamFileVersionsPage";
import TeamMediaPage from "./pages/TeamMediaPage";
import TeamRecycleBinPage from "./pages/TeamRecycleBinPage";
import TeamSharesPage from "./pages/TeamSharesPage";
import PublicRequestPage from "./pages/PublicRequestPage";
import OfflinePage from "./pages/OfflinePage";
import PWAInstallPrompt from "./components/PWAInstallPrompt";
import RecycleBinPage from "./pages/RecycleBinPage";
import SharesPage from "./pages/SharesPage";
import SharedPage from "./pages/SharedPage";
import AdminDashboardPage from "./pages/AdminDashboardPage";
import AdminUserManagementPage from "./pages/AdminUserManagementPage";
import AdminCreateAdminPage from "./pages/AdminCreateAdminPage";
import NotFoundPage from "./pages/NotFoundPage";
import { useEffect } from "react";
import type { ReactNode } from "react";

function ProtectedRoute({
  children,
  accountPage,
}: {
  children: ReactNode;
  accountPage?: boolean;
}) {
  const { isAuthenticated, isLoading, user } = useAuth();

  if (isLoading) {
    return <div>Loading...</div>;
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace />;
  }

  if (user?.is_admin && !accountPage) {
    return <Navigate to="/admin" replace />;
  }

  return <>{children}</>;
}

function AdminRoute({ children }: { children: ReactNode }) {
  const { isAuthenticated, isLoading, user } = useAuth();

  if (isLoading) {
    return <div>Loading...</div>;
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace />;
  }

  if (!user?.is_admin) {
    return <Navigate to="/" replace />;
  }

  return <>{children}</>;
}

function PublicRoute({ children }: { children: ReactNode }) {
  const { isAuthenticated, isLoading, user } = useAuth();

  if (isLoading) {
    return <div>Loading...</div>;
  }

  if (isAuthenticated) {
    return <Navigate to={user?.is_admin ? "/admin" : "/"} replace />;
  }

  return <>{children}</>;
}

function HomeRedirect() {
  const { isAuthenticated, isLoading, user } = useAuth();
  if (isLoading) return <div>Loading...</div>;
  if (!isAuthenticated || !user) return <Navigate to="/login" replace />;
  if (user.is_admin) return <Navigate to="/admin" replace />;
  return <Navigate to={`/${user.user_hash}`} replace />;
}

function OldFolderRedirect() {
  const { folderId } = useParams<{ folderId: string }>();
  const { isAuthenticated, isLoading, user } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    if (isLoading) return;
    if (!isAuthenticated || !user || !folderId) {
      navigate("/login", { replace: true });
      return;
    }
    folderService
      .get(folderId)
      .then((folder) => {
        navigate(`/${user.user_hash}/${encodeURIComponent(folder.name)}`, {
          replace: true,
        });
      })
      .catch(() => {
        navigate(`/${user.user_hash}`, { replace: true });
      });
  }, [folderId, user, isAuthenticated, isLoading, navigate]);

  return <div>Redirecting...</div>;
}

function AppRoutes() {
  return (
    <Routes>
      <Route
        path="/favorites"
        element={
          <ProtectedRoute>
            <DriveShortcutsPage key="favorites" recent={false} />
          </ProtectedRoute>
        }
      />
      <Route
        path="/recent"
        element={
          <ProtectedRoute>
            <DriveShortcutsPage key="recent" recent />
          </ProtectedRoute>
        }
      />
      <Route
        path="/activity"
        element={
          <ProtectedRoute>
            <ActivityPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/admin/activity"
        element={
          <AdminRoute>
            <ActivityPage admin />
          </AdminRoute>
        }
      />
      <Route
        path="/admin/users/:userId/storage"
        element={
          <AdminRoute>
            <AdminStoragePage />
          </AdminRoute>
        }
      />
      <Route
        path="/file/:fileId/versions"
        element={
          <ProtectedRoute>
            <FileVersionsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/security"
        element={
          <ProtectedRoute accountPage>
            <SecurityPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/login"
        element={
          <PublicRoute>
            <LoginPage />
          </PublicRoute>
        }
      />
      <Route
        path="/register"
        element={
          <PublicRoute>
            <RegisterPage />
          </PublicRoute>
        }
      />
      <Route
        path="/admin"
        element={
          <AdminRoute>
            <AdminDashboardPage />
          </AdminRoute>
        }
      />
      <Route
        path="/admin/users"
        element={
          <AdminRoute>
            <AdminUserManagementPage />
          </AdminRoute>
        }
      />
      <Route
        path="/admin/create-admin"
        element={
          <AdminRoute>
            <AdminCreateAdminPage />
          </AdminRoute>
        }
      />
      <Route
        path="/recycle-bin"
        element={
          <ProtectedRoute>
            <RecycleBinPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/shares"
        element={
          <ProtectedRoute>
            <SharesPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/profile"
        element={
          <ProtectedRoute accountPage>
            <ProfilePage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/media"
        element={
          <ProtectedRoute>
            <MediaLibraryPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/storage-insights"
        element={
          <ProtectedRoute>
            <StorageInsightsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/requests"
        element={
          <ProtectedRoute>
            <UploadRequestsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces"
        element={
          <ProtectedRoute>
            <TeamSpacesPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId"
        element={
          <ProtectedRoute>
            <TeamSpacePage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/members"
        element={
          <ProtectedRoute>
            <TeamMembersPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/media"
        element={
          <ProtectedRoute>
            <TeamMediaPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/recycle-bin"
        element={
          <ProtectedRoute>
            <TeamRecycleBinPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/shares"
        element={
          <ProtectedRoute>
            <TeamSharesPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/folders/:folderId/permissions"
        element={
          <ProtectedRoute>
            <TeamFolderPermissionsPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/team-spaces/:spaceId/files/:fileId/versions"
        element={
          <ProtectedRoute>
            <TeamFileVersionsPage />
          </ProtectedRoute>
        }
      />
      <Route path="/r/:token" element={<PublicRequestPage />} />
      <Route path="/offline" element={<OfflinePage />} />
      <Route path="/s/:token" element={<SharedPage />} />
      <Route
        path="/folder/:folderId"
        element={
          <ProtectedRoute>
            <OldFolderRedirect />
          </ProtectedRoute>
        }
      />
      <Route path="/" element={<HomeRedirect />} />
      <Route
        path="/:userHash"
        element={
          <ProtectedRoute>
            <DashboardPage />
          </ProtectedRoute>
        }
      />
      <Route
        path="/:userHash/*"
        element={
          <ProtectedRoute>
            <DashboardPage />
          </ProtectedRoute>
        }
      />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  );
}

function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <PWAInstallPrompt />
        <AppRoutes />
      </AuthProvider>
    </BrowserRouter>
  );
}

export default App;
