type Props = { file: string; width: number; height: number; /** `focus x y` in a layout file. */ focus?: [number, number]; zoom?: number };

/** A drawing from public/art. It fills its box and is cropped around the focus. It is decoration, so it has no alt text. */
export function Art({ file, width, height, focus = [0.5, 0.5], zoom = 1 }: Props) {
  const at = `${focus[0] * 100}% ${focus[1] * 100}%`;
  return (
    <span aria-hidden="true" style={{ display: "block", flex: "none", width, height, overflow: "hidden" }}>
      <img src={`/art/${file}`} alt="" style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: at, transform: zoom === 1 ? undefined : `scale(${zoom})`, transformOrigin: at }} />
    </span>
  );
}
