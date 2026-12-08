export function SvgIcon({
  path,
  viewBox = "0 0 20 20",
  size = 18,
}: {
  path: string;
  viewBox?: string;
  size?: number;
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox={viewBox}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {path.split("|").map((d, i) => {
        const isCircle = d.startsWith("circle:");
        const isRect = d.startsWith("rect:");
        if (isCircle) {
          const [cx, cy, r] = d.replace("circle:", "").split(" ").map(Number);
          return <circle key={i} cx={cx} cy={cy} r={r} />;
        }
        if (isRect) {
          const [x, y, w, h, rx] = d.replace("rect:", "").split(" ").map(Number);
          return <rect key={i} x={x} y={y} width={w} height={h} rx={rx || 0} />;
        }
        return <path key={i} d={d} />;
      })}
    </svg>
  );
}
