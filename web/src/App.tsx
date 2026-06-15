import { BrowserRouter, Routes, Route } from "react-router-dom";
import Layout from "./components/Layout";
import Dashboard from "./pages/Dashboard";
import SearchPage from "./pages/Search";
import SummaryPage from "./pages/Summary";
import PersonsPage from "./pages/Persons";
import BodiesPage from "./pages/Bodies";
import TasksPage from "./pages/Tasks";
import SettingsPage from "./pages/Settings";
import EventsPage from "./pages/Events";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route path="/" element={<Dashboard />} />
          <Route path="/search" element={<SearchPage />} />
          <Route path="/summary" element={<SummaryPage />} />
          <Route path="/events" element={<EventsPage />} />
          <Route path="/persons" element={<PersonsPage />} />
          <Route path="/bodies" element={<BodiesPage />} />
          <Route path="/tasks" element={<TasksPage />} />
          <Route path="/settings" element={<SettingsPage />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
