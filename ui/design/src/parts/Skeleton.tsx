/** A grey bar where words will be. Wrap a group of them in one element with aria-busy="true". */
export function Skeleton({ width, height = 10 }: { width: number; height?: number }) {
  return <span aria-hidden="true" style={{ display: "block", width, height, borderRadius: 3, background: "var(--hair)" }} />;
}
