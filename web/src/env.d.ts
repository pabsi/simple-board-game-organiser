/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** "X.Y.Z+<commit>" in release images; unset outside Docker builds. */
  readonly VITE_APP_VERSION?: string
}
