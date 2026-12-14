import { Navigate, Route, Routes } from "react-router";
import { Layout } from "./components/Layout";
import { AppsPage } from "./pages/AppsPage";
import { AppPage } from "./pages/AppPage";

export function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/" element={<AppsPage />} />
        <Route path="/apps/:id" element={<AppPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </Layout>
  );
}
