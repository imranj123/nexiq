import { Link } from "react-router-dom";

// Placeholders until the legal texts land (P12). The routes exist now so
// emails and the sign-in pages can link to them.
function LegalPage({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <main className="mx-auto max-w-2xl space-y-4 px-4 py-12">
      <Link to="/" className="text-sm text-primary hover:underline">
        ← NEXIQ
      </Link>
      <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
      <div className="space-y-3 text-muted-foreground">{children}</div>
    </main>
  );
}

export function Terms() {
  return (
    <LegalPage title="Terms of service">
      <p>The terms of service will be published here before general availability.</p>
    </LegalPage>
  );
}

export function Privacy() {
  return (
    <LegalPage title="Privacy">
      <p>The privacy notice will be published here before general availability.</p>
    </LegalPage>
  );
}
