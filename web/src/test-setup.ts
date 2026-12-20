// Extends vitest's expect with @testing-library/jest-dom matchers (toBeInTheDocument, toBeChecked, …)
// and cleans up the DOM between tests.
import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// jsdom still lacks <dialog>'s showModal/close; give tests the minimal behavior the app relies on
// (the open attribute and the close event) so modal components are testable.
if (typeof HTMLDialogElement !== "undefined") {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
}

// jsdom does no layout and so ships no scrollIntoView; components that keep an element in view call it
// unconditionally. There is nothing to assert about scrolling here, so a no-op is enough.
if (typeof Element !== "undefined") {
  Element.prototype.scrollIntoView ??= () => {};
  // TanStack Router calls scrollTo on the persistent reader when the destination has no hash.
  Element.prototype.scrollTo ??= function (this: Element, options?: ScrollToOptions | number, y?: number) {
    this.scrollLeft = (typeof options === "number" ? options : options?.left) ?? this.scrollLeft;
    this.scrollTop = (typeof options === "number" ? y : options?.top) ?? this.scrollTop;
  };
}

afterEach(() => {
  cleanup();
});
