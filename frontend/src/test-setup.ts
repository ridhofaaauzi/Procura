import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/react";

// Rute dimuat lazy (dynamic import) sehingga render pertama lebih lambat di jsdom.
configure({ asyncUtilTimeout: 5000 });
