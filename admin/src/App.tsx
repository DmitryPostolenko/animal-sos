import { StaffConsole } from "./auth/StaffConsole";
import { ReadinessPanel } from "./operations/ReadinessPanel";

export function App() {
  return (
    <>
      <header className="site-header">
        <div className="page-width header-content">
          <span className="wordmark">Animal SOS</span>
          <span className="environment">Local environment</span>
        </div>
      </header>
      <main className="page-width">
        <h1>Admin console</h1>
        <ReadinessPanel />
        <StaffConsole />
      </main>
    </>
  );
}
