/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Routes, Route, Navigate, Outlet, Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { AppShell, NavLink, Title, Group, Anchor, Button, Loader, Center } from '@mantine/core';
import { AuthProvider } from './features/auth/AuthProvider';
import { useAuth } from './features/auth/authContext';
import LoginPage from './features/auth/LoginPage';
import ArchivedBanner from './features/cases/ArchivedBanner';
import CaseListPage from './features/cases/CaseListPage';
import CaseOverviewPage from './features/cases/CaseOverviewPage';
import PeoplePage from './features/people/PeoplePage';
import DocumentsPage from './features/documents/DocumentsPage';
import LifeEventsPage from './features/life-events/LifeEventsPage';
import ClaimLinesPage from './features/claim-lines/ClaimLinesPage';
import ApplicationsPage from './features/applications/ApplicationsPage';
import ComparisonPage from './features/comparison/ComparisonPage';
import TrashPage from './features/trash/TrashPage';
import GlobalTrashPage from './features/trash/GlobalTrashPage';
import ErrorBoundary from './components/ErrorBoundary';
import NotFoundPage from './components/NotFoundPage';

function CaseNav() {
  const { caseId } = useParams<{ caseId: string }>();
  return (
    <>
      <Group gap="xs" mb="md">
        <Anchor component={Link} to={`/cases/${caseId}`} size="sm">Overview</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/people`} size="sm">People</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/life-events`} size="sm">Life Events</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/documents`} size="sm">Documents</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/claim-lines`} size="sm">Claim Lines</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/applications`} size="sm">Applications</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/comparison`} size="sm">Comparison</Anchor>
        <Anchor component={Link} to={`/cases/${caseId}/trash`} size="sm">Trash</Anchor>
      </Group>
      <ArchivedBanner caseId={caseId!} />
    </>
  );
}

// Sends a signed-out user, or one whose session has expired, to the login
// screen, remembering where they were heading.
function RequireAuth() {
  const { authenticated, checking } = useAuth();
  const location = useLocation();
  if (checking) return <Center h="100vh"><Loader /></Center>;
  if (!authenticated) return <Navigate to="/login" replace state={{ from: location }} />;
  return <Outlet />;
}

function AppLayout() {
  const { logout } = useAuth();
  const navigate = useNavigate();
  const { pathname } = useLocation();

  async function handleLogout() {
    await logout();
    navigate('/login', { replace: true });
  }

  return (
    <AppShell
      header={{ height: 56 }}
      navbar={{ width: 220, breakpoint: 'sm' }}
      padding="md"
    >
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Link to="/cases" style={{ textDecoration: 'none', color: 'inherit' }}>
            <Title order={4}>Doc Tracker</Title>
          </Link>
          <Button variant="subtle" size="xs" onClick={handleLogout}>
            Sign out
          </Button>
        </Group>
      </AppShell.Header>

      <AppShell.Navbar p="xs">
        <NavLink component={Link} to="/cases" label="Cases" />
        <NavLink component={Link} to="/trash" label="Trash" />
      </AppShell.Navbar>

      <AppShell.Main>
        {/* Keyed by page, so moving to another page clears a crash. */}
        <ErrorBoundary key={pathname}>
          <Outlet />
        </ErrorBoundary>
      </AppShell.Main>
    </AppShell>
  );
}

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppLayout />}>
            <Route path="/" element={<Navigate to="/cases" replace />} />
            <Route path="/trash" element={<GlobalTrashPage />} />
            <Route path="/cases" element={<CaseListPage />} />
            <Route path="/cases/:caseId" element={<><CaseNav /><CaseOverviewPage /></>} />
            <Route
              path="/cases/:caseId/people"
              element={<><CaseNav /><PeoplePage /></>}
            />
            <Route
              path="/cases/:caseId/life-events"
              element={<><CaseNav /><LifeEventsPage /></>}
            />
            <Route
              path="/cases/:caseId/documents"
              element={<><CaseNav /><DocumentsPage /></>}
            />
            <Route
              path="/cases/:caseId/claim-lines"
              element={<><CaseNav /><ClaimLinesPage /></>}
            />
            <Route
              path="/cases/:caseId/applications"
              element={<><CaseNav /><ApplicationsPage /></>}
            />
            <Route
              path="/cases/:caseId/comparison"
              element={<><CaseNav /><ComparisonPage /></>}
            />
            <Route
              path="/cases/:caseId/trash"
              element={<><CaseNav /><TrashPage /></>}
            />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  );
}
