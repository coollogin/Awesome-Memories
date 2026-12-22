// jest-dom adds custom jest matchers for asserting on DOM nodes.
// allows you to do things like:
// expect(element).toHaveTextContent(/react/i)
// learn more: https://github.com/testing-library/jest-dom
import '@testing-library/jest-dom'
import '@testing-library/user-event'

import { setupLocalization } from '../src/localization'

if (typeof globalThis.IntersectionObserver === 'undefined') {
  class IntersectionObserverStub implements IntersectionObserver {
    readonly root = null
    readonly rootMargin = ''
    readonly thresholds: ReadonlyArray<number> = []
    private callback: IntersectionObserverCallback

    constructor(callback: IntersectionObserverCallback) {
      this.callback = callback
    }

    disconnect() {}
    observe(target: Element) {
      const rect = {
        x: 1,
        y: 1,
        width: 1,
        height: 1,
        top: 1,
        right: 2,
        bottom: 2,
        left: 1,
        toJSON: () => rect,
      }
      const entry = {
        isIntersecting: true,
        target,
        boundingClientRect: rect,
        intersectionRect: rect,
        rootBounds: rect,
        intersectionRatio: 1,
        time: 0,
      }
      this.callback(
        [entry as unknown as IntersectionObserverEntry],
        this as unknown as IntersectionObserver
      )
    }
    takeRecords(): IntersectionObserverEntry[] {
      return []
    }
    unobserve() {}
  }

  globalThis.IntersectionObserver =
    IntersectionObserverStub as unknown as typeof IntersectionObserver
}

// setup localization to make it easier to select elements by text
setupLocalization()
