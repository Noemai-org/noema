import { useEffect, useRef, type ReactNode } from "react";

type Props = { title: string; children: ReactNode; width?: number; onClose: () => void };

/** Over the page, with the shade behind it. The browser keeps the keyboard inside and closes it on Escape. On a phone it comes up from the bottom. */
export function Dialog({ title, children, width = 560, onClose }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog ref={ref} className="dialog col" aria-label={title} style={{ ["--dw" as string]: `${width}px`, gap: 18 }} onCancel={(e) => { e.preventDefault(); onClose(); }}>
      {children}
    </dialog>
  );
}
