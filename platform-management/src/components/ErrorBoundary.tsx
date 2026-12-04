import { Component, type ReactNode } from "react";

interface State {
  hasError: boolean;
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { hasError: false };

  static getDerivedStateFromError(): State {
    return { hasError: true };
  }

  render() {
    if (this.state.hasError) {
      return (
        <div role="alert" className="mx-auto my-12 max-w-md rounded-xl border border-red-200 bg-white p-6 text-center shadow-xs">
          <h2 className="text-base font-semibold text-slate-900">Terjadi kesalahan tampilan</h2>
          <p className="mt-1 text-sm text-slate-500">Halaman gagal dirender. Muat ulang untuk mencoba kembali.</p>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="mt-4 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
          >
            Muat ulang
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}
