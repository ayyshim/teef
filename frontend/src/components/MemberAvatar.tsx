import React, { useEffect, useState } from 'react';
import { getMemberAvatarUrl } from '../lib/api';

interface MemberAvatarProps {
  name: string;
  avatarUrl?: string;
  monogram?: string;
  accentHex?: string;
  className?: string;
  title?: string;
}

export const MemberAvatar: React.FC<MemberAvatarProps> = ({
  name,
  avatarUrl,
  monogram,
  accentHex = '#E05A47',
  className = 'w-7 h-7 rounded-lg',
  title,
}) => {
  const [failed, setFailed] = useState(false);
  const src = getMemberAvatarUrl(name, avatarUrl);

  useEffect(() => {
    setFailed(false);
  }, [src]);

  if (failed) {
    return (
      <span
        title={title}
        style={{ backgroundColor: `${accentHex}22`, color: accentHex }}
        className={`${className} font-mono-tabular text-[10px] font-bold inline-flex items-center justify-center shrink-0`}
      >
        {(monogram || name.slice(0, 2) || 'AG').toUpperCase()}
      </span>
    );
  }

  return (
    <img
      src={src}
      alt={name}
      title={title}
      onError={() => setFailed(true)}
      className={`${className} object-cover shrink-0 bg-[#F2F0EB] dark:bg-[#1E2430]`}
    />
  );
};
