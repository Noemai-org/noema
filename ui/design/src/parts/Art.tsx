type Props = {
  file: string;
  /** The part that stays in view when the box is a different shape: 0 to 1 from the left, and from the top. */
  focus?: [number, number];
};

/** A drawing from public/art. It fills whatever box it is in and is cropped around the focus. It is decoration, so it has no alt text. */
export function Art({ file, focus = [0.5, 0.5] }: Props) {
  return <span className="art" aria-hidden="true"><img src={`/art/${file}`} alt="" style={{ objectPosition: `${focus[0] * 100}% ${focus[1] * 100}%` }} /></span>;
}
