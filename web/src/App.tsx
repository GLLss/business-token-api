import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth/AuthContext';
import Login from './pages/Login';
import Register from './pages/Register';
import OpsWorkspace from './ops/OpsWorkspace';
import ConsoleWorkspace from './console/ConsoleWorkspace';

export default function App() {
  return (
    <AuthProvider>
      <AppRoutes />
    </AuthProvider>
  );
}

function AppRoutes() {
  const { session, loading, logout } = useAuth();
  const location = useLocation();
  if (loading) return <main className="login-page"><p className="muted">加载会话...</p></main>;

  if (!session) {
    const requestedOpsEntry = location.pathname.startsWith('/ops') || location.pathname.startsWith('/admin');
    return (
      <Routes>
        <Route path="/admin/login" element={<Login mode="ops" />} />
        <Route path="/login" element={<Login mode="customer" />} />
        <Route path="/register" element={<Register />} />
        <Route path="*" element={<Navigate to={requestedOpsEntry ? '/admin/login' : '/login'} replace />} />
      </Routes>
    );
  }

  if (session.role.startsWith('ops_')) {
    return (
      <Routes>
        <Route path="/admin/login" element={<Navigate to="/ops/overview" replace />} />
        <Route path="/login" element={<Navigate to="/ops/overview" replace />} />
        <Route path="/ops/*" element={<OpsWorkspace />} />
        <Route path="*" element={<Navigate to="/ops/overview" replace />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route path="/login" element={<Navigate to="/console/overview" replace />} />
      <Route path="/admin/login" element={<Navigate to="/console/overview" replace />} />
      <Route path="/" element={<Navigate to="/console/overview" replace />} />
      <Route path="/console/*" element={<ConsoleWorkspace token={session.token ?? ''} session={session} onLogout={logout} />} />
      <Route path="*" element={<Navigate to="/console/overview" replace />} />
    </Routes>
  );
}
