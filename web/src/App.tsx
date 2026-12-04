import { Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth/AuthContext';
import AppShell from './components/AppShell';
import Dashboard from './pages/Dashboard';
import Login from './pages/Login';
import APIKeys from './pages/APIKeys';
import RequestLogs from './pages/RequestLogs';
import TraceDetail from './pages/TraceDetail';
import Finance from './pages/Finance';
import SystemHealth from './pages/SystemHealth';
import Plans from './pages/Plans';
import FinanceCenter from './pages/FinanceCenter';
import Analysis from './pages/Analysis';
import ModelPrices from './pages/ModelPrices';
import Alerts from './pages/Alerts';
import AuditLogs from './pages/AuditLogs';
import OrgSettings from './pages/OrgSettings';
import { OpsConfigs, OpsCustomers, OpsObservability, OpsPlans, OpsPrices, OpsReconciliation, OpsRisk, OpsRouting } from './pages/Operations';

export default function App() {
  return (
    <AuthProvider>
      <AppRoutes />
    </AuthProvider>
  );
}

function AppRoutes() {
  const { session, loading, logout } = useAuth();
  if (loading) return <main className="login-page"><p className="muted">加载会话...</p></main>;
  if (!session) return <Routes><Route path="/login" element={<Login />} /><Route path="*" element={<Navigate to="/login" replace />} /></Routes>;
  return (
    <AppShell session={session} onLogout={logout}>
      <Routes>
        <Route path="/login" element={<Navigate to="/console/overview" replace />} />
        <Route path="/" element={<Navigate to="/console/overview" replace />} />
        <Route path="/console/overview" element={<Dashboard />} />
        <Route path="/console/api-keys" element={<APIKeys />} />
        <Route path="/console/request-logs" element={<RequestLogs />} />
        <Route path="/console/trace/:traceId" element={<TraceDetail />} />
        <Route path="/console/finance" element={<Finance />} />
        <Route path="/console/system-health" element={<SystemHealth />} />
        <Route path="/console/plans" element={<Plans />} />
        <Route path="/console/finance-center" element={<FinanceCenter />} />
        <Route path="/console/analysis" element={<Analysis />} />
        <Route path="/console/model-prices" element={<ModelPrices />} />
        <Route path="/console/alerts" element={<Alerts />} />
        <Route path="/console/audit-logs" element={<AuditLogs />} />
        <Route path="/console/settings" element={<OrgSettings />} />
        <Route path="/console/ops/customers" element={<OpsCustomers />} />
        <Route path="/console/ops/plans" element={<OpsPlans />} />
        <Route path="/console/ops/prices" element={<OpsPrices />} />
        <Route path="/console/ops/routing" element={<OpsRouting />} />
        <Route path="/console/ops/configs" element={<OpsConfigs />} />
        <Route path="/console/ops/reconciliation" element={<OpsReconciliation />} />
        <Route path="/console/ops/risk" element={<OpsRisk />} />
        <Route path="/console/ops/observability" element={<OpsObservability />} />
      </Routes>
    </AppShell>
  );
}
