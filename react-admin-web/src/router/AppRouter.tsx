import { lazy, Suspense, useEffect } from "react";
import {
  Navigate,
  Route,
  Routes,
  useLocation,
  useRoutes,
} from "react-router-dom";

import { LoadingScreen } from "@/components/LoadingScreen";
import AdminLayout from "@/layout/AdminLayout";
import ForbiddenPage from "@/pages/errors/ForbiddenPage";
import NotFoundPage from "@/pages/errors/NotFoundPage";
import LoginPage from "@/pages/LoginPage";
import { buildMenuRoutes } from "@/router/menu";
import { useAuthStore } from "@/stores/auth";
import { useLanguage } from "@/i18n";

const AccountPage = lazy(() => import("@/pages/account/AccountPage"));

function DynamicContent() {
  useLanguage();
  const menus = useAuthStore((state) => state.menus);
  const routes = [
    ...buildMenuRoutes(menus),
    {
      path: "account/:section?",
      element: (
        <Suspense fallback={<LoadingScreen />}>
          <AccountPage />
        </Suspense>
      ),
    },
    { path: "403", element: <ForbiddenPage /> },
    { path: "*", element: <NotFoundPage /> },
  ];
  return useRoutes(routes);
}

function ProtectedApp() {
  const location = useLocation();
  const { token, user, restored, restore } = useAuthStore();

  useEffect(() => {
    void restore();
  }, [restore]);

  if (!restored) return <LoadingScreen />;
  if (!token || !user)
    return <Navigate to="/login" state={{ from: location }} replace />;
  if (user.mustChangePassword && location.pathname !== "/account/password") {
    return <Navigate to="/account/password" replace />;
  }

  return (
    <AdminLayout>
      <DynamicContent />
    </AdminLayout>
  );
}

export default function AppRouter() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/*" element={<ProtectedApp />} />
    </Routes>
  );
}
