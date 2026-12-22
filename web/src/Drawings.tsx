// Paper drawings for the pages about one pair of clouds.
const cloud = "M30 76C14 76 5 64 9 51c3-10 12-15 21-14 2-16 17-27 33-25 13 1 22 10 25 20 15-2 28 9 28 23 0 12-10 21-22 21z";

export function Doc() {
  return (
    <g>
      <path d="M-19-25H9L21-13V25H-19z" fill="#0a1440" opacity=".22" transform="translate(4 5)" />
      <path d="M-19-25H9L21-13V25H-19z" fill="#ffd02e" />
      <path d="M9-25V-13H21z" fill="#d99e00" />
      <path d="M-11-4H12M-11 5H12M-11 14H3" stroke="#0a1440" strokeWidth="3" strokeLinecap="round" />
    </g>
  );
}

// A paper cloud with its name, centred on 0,0.
export function Cloud({ name }: { name: string }) {
  return (
    <>
      <g transform="scale(1.75) translate(-62 -46)">
        <path d={cloud} fill="#0a1440" opacity=".22" transform="translate(4 6)" />
        <path d={cloud} fill="#fff" className="d-body" />
        <path d="M30 76C14 76 5 64 9 51c1-4 3-7 6-9 0 14 12 23 28 23h72c-4 7-12 11-21 11z" fill="#cfdcff" />
      </g>
      <text y="6" textAnchor="middle">{name}</text>
    </>
  );
}
