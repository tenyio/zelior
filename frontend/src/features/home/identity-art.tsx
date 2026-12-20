export function GuestAvatar() {
  return (
    <svg
      viewBox="0 0 160 160"
      className="size-full overflow-visible"
      aria-hidden="true"
      stroke="#443745"
      strokeWidth="3.6"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <ellipse
        cx="78"
        cy="142"
        rx="51"
        ry="6"
        fill="#584967"
        opacity=".13"
        stroke="none"
      />
      <g className="kitten-tail">
        <path d="M104 132Q145 141 137 107" strokeWidth="19" fill="none" />
        <path
          d="M104 132Q145 141 137 107"
          strokeWidth="12"
          stroke="#ffbd79"
          fill="none"
        />
        <path d="M137 107l.6 4" strokeWidth="12" stroke="#fff9ee" />
      </g>
      <path d="M42 137Q36 93 76 87Q116 93 110 137Z" fill="#fffaf2" />
      <path
        d="M49 139q-2-21 18-12l3 12ZM84 139l3-12q20-9 18 12Z"
        fill="#fffaf2"
      />
      <g className="kitten-head">
        <path
          d="M28 67Q23 21 35 23Q46 25 60 41Q73 37 91 41Q111 20 118 25Q124 34 122 64C151 120 35 124 20 91Q14 81 28 67Z"
          fill="#fffbf4"
        />
        <path
          d="M30 60Q28 19 38 26L59 44Q75 39 89 43Q70 47 67 57T44 63Q34 62 30 68Z"
          fill="#ffbd79"
          stroke="none"
        />
        <path
          d="M36 51L35 34L48 47ZM104 46L115 34L114 52Z"
          stroke="none"
          fill="#ffaaa4"
        />
        <g stroke="none" fill="#ffb3ae">
          <ellipse cx="42" cy="87" rx="9" ry="4.6" />
          <ellipse cx="108" cy="87" rx="9" ry="4.6" />
        </g>
        <g className="kitten-eyes" stroke="none" fill="#382f40">
          {[51, 99].map((x) => (
            <g key={x}>
              <ellipse cx={x} cy="75" rx="6" ry="7.5" />
              <circle cx={x - 2} cy="72" r="2.3" fill="white" />
            </g>
          ))}
        </g>
        <path d="M72 81h6l-3 3Z" fill="#cd7e7b" strokeWidth="2" />
        <path
          d="M75 84q-4 8-10 2m10-2q4 8 10 2M28 80l-16-4m16 11-15 4m110-10 15-4m-15 11 14 4"
          fill="none"
          strokeWidth="2.6"
        />
      </g>
      <g className="kitten-question" stroke="none" fill="var(--accent)">
        <path
          d="M128 21c0-16 24-16 24-2 0 10-12 9-12 19"
          stroke="currentColor"
          color="var(--accent)"
          strokeWidth="6.5"
          fill="none"
        />
        <circle cx="140" cy="49" r="3.8" />
      </g>
    </svg>
  )
}
