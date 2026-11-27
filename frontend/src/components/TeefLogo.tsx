import React from 'react';

interface TeefLogoProps {
  className?: string;
}

export const TeefLogo: React.FC<TeefLogoProps> = ({ className = 'w-6 h-6' }) => {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 100 100"
      fill="none"
      role="img"
      aria-label="Teef"
      className={`shrink-0 ${className}`}
    >
      <rect x="0" y="0" width="100" height="100" rx="22" fill="#E05A47" />
      <path
        d="M 16.5 60 C 11 65.5, 11 72.5, 16.8 78.2 C 24.5 86, 36.5 89.5, 50 89.5 C 63.5 89.5, 75.5 86, 83.2 78.2 C 89 72.5, 89 65.5, 83.5 60 L 78 55 L 22 55 Z"
        fill="#161B26"
      />
      <path
        d="M 50 11.5 C 33.5 11.5, 23 20.5, 19.5 34.5 L 16.8 60.5 C 16 71, 30.5 80, 50 80 C 69.5 80, 84 71, 83.2 60.5 L 80.5 34.5 C 77 20.5, 66.5 11.5, 50 11.5 Z"
        fill="#FAF9F5"
      />
      <path
        d="M 27.5 18.5 L 72.5 18.5 L 78.5 26 L 21.5 26 Z"
        fill="#161B26"
        stroke="#161B26"
        strokeWidth="1.2"
        strokeLinejoin="round"
      />
      <circle cx="64.5" cy="33.5" r="4.5" fill="#161B26" />
      <path
        d="M 19.2 29.2 L 35.5 29.2 L 35.5 36.8 L 17.8 36.8 Z"
        fill="#161B26"
        stroke="#161B26"
        strokeWidth="1"
        strokeLinejoin="round"
      />
      <circle cx="35.5" cy="33.5" r="9" fill="#161B26" />
      <circle cx="35.5" cy="33.5" r="5.4" fill="#263144" />
      <circle cx="35.5" cy="33.5" r="2.8" fill="#22E5E5" />
      <path
        d="M 42 71.5 Q 50 77 58 71.5"
        fill="none"
        stroke="#161B26"
        strokeWidth="3.2"
        strokeLinecap="round"
      />
      <path
        d="M 33.2 63.5 C 33.2 74, 35.5 83, 39.2 86 C 41.4 83.2, 42.2 75.2, 42 63.5 Z"
        fill="#FAF9F5"
        stroke="#161B26"
        strokeWidth="3"
        strokeLinejoin="round"
      />
      <path
        d="M 66.8 63.5 C 66.8 74, 64.5 83, 60.8 86 C 58.6 83.2, 57.8 75.2, 58 63.5 Z"
        fill="#FAF9F5"
        stroke="#161B26"
        strokeWidth="3"
        strokeLinejoin="round"
      />
      <circle cx="36.2" cy="56.2" r="13.4" fill="#FAF9F5" stroke="#161B26" strokeWidth="3.4" />
      <circle cx="63.8" cy="56.2" r="13.4" fill="#FAF9F5" stroke="#161B26" strokeWidth="3.4" />
      <path
        d="M 42.2 44 C 44.5 39.2, 55.5 39.2, 57.8 44 C 55.5 47.5, 52.5 51, 50 53 C 47.5 51, 44.5 47.5, 42.2 44 Z"
        fill="#161B26"
      />
      <path
        d="M 14 79.2 A 8.8 8.8 0 0 1 30.5 77.8"
        fill="none"
        stroke="#E05A47"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
      <circle cx="22.5" cy="81.5" r="7.2" fill="#161B26" />
      <circle cx="22.5" cy="81.5" r="2.9" fill="#E05A47" />
      <path
        d="M 69.5 77.8 A 8.8 8.8 0 0 1 86 79.2"
        fill="none"
        stroke="#E05A47"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
      <circle cx="77.5" cy="81.5" r="7.2" fill="#161B26" />
      <circle cx="77.5" cy="81.5" r="2.9" fill="#E05A47" />
    </svg>
  );
};
