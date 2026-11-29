import { Component, type ErrorInfo, type ReactNode } from "react";
import { useLocation } from "react-router-dom";
import { AlertTriangle } from "lucide-react";
import { Button } from "@/components/ui/button";

interface Props {
  children: ReactNode;
  // Berubahnya nilai ini (mis. pindah halaman) membersihkan error sehingga pengguna tidak terjebak.
  resetKey?: string;
}

interface State {
  failed: boolean;
}

// Menangkap error render yang tak terduga agar pengguna tidak melihat layar putih.
// Detail error hanya ke konsol developer; tidak ditampilkan ke pengguna.
class Boundary extends Component<Props, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    if (import.meta.env.DEV) console.error(error, info.componentStack);
  }

  componentDidUpdate(prev: Props) {
    if (this.state.failed && prev.resetKey !== this.props.resetKey) this.setState({ failed: false });
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div role="alert" className="mx-auto mt-16 flex max-w-md flex-col items-center gap-3 rounded-lg border p-8 text-center">
        <AlertTriangle className="size-8 text-destructive" />
        <h1 className="text-lg font-semibold">Terjadi kesalahan tak terduga</h1>
        <p className="text-sm text-muted-foreground">Halaman tidak dapat ditampilkan. Data Anda tidak berubah.</p>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => this.setState({ failed: false })}>
            Coba lagi
          </Button>
          <Button onClick={() => window.location.assign("/")}>Ke beranda</Button>
        </div>
      </div>
    );
  }
}

export function ErrorBoundary({ children }: { children: ReactNode }) {
  const { pathname } = useLocation();
  return <Boundary resetKey={pathname}>{children}</Boundary>;
}
