/** The AI student, drawn as a classmate. Decoration only: the words "AI student" always stand next to it. */
export const Face = () => (
  <svg className="face" viewBox="0 0 120 120" aria-hidden="true">
    <path fill="#3a0b2e" d="M20 66C18 34 36 14 62 14s42 20 40 50c4 1 7 5 6 11-1 5-5 8-9 8-6 16-20 25-38 25S28 99 22 84c-5 0-9-3-10-8-1-6 3-10 8-10z" />
    <path fill="#ffd9c2" d="M30 60c8-1 16-6 21-14 8 9 24 14 40 13 3 24-8 40-30 40S28 84 30 60z" />
    <g fill="#3a0b2e"><ellipse cx="47" cy="70" rx="4" ry="5.5" /><ellipse cx="74" cy="70" rx="4" ry="5.5" /><ellipse cx="61" cy="86" rx="5" ry="6" /></g>
    <path d="M40 57q6-5 12-2M69 54q7-4 12 2" fill="none" stroke="#3a0b2e" strokeWidth="3" strokeLinecap="round" />
  </svg>
)
