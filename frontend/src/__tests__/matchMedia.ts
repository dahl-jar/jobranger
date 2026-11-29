class FakeMediaQueryList extends EventTarget {
  readonly matches = false
}

export function installMatchMedia(): void {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: () => new FakeMediaQueryList(),
  })
}
