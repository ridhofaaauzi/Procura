import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/react";

// Rute dimuat lazy (dynamic import) sehingga render pertama lebih lambat di jsdom.
configure({ asyncUtilTimeout: 5000 });

// jsdom belum menyediakan API yang dipakai Radix (Select/Popover): tanpa ini komponen berhenti saat dibuka.
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.setPointerCapture ??= () => undefined;
Element.prototype.releasePointerCapture ??= () => undefined;
Element.prototype.scrollIntoView ??= () => undefined;
