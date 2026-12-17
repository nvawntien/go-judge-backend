'use client';

import type { CSSProperties } from 'react';
import { TrackSelect } from '@/components/primitives';
import type { ContentTrack } from '@/lib/types';

export function TrackFilter({
  value,
  onChange,
  ariaLabel = 'Filter by track',
  style,
}: {
  value: ContentTrack | '';
  onChange: (value: ContentTrack | '') => void;
  ariaLabel?: string;
  style?: CSSProperties;
}) {
  return (
    <TrackSelect<ContentTrack | ''>
      value={value}
      onChange={onChange}
      ariaLabel={ariaLabel}
      prefix="Track"
      style={{ minWidth: 192, ...style }}
    />
  );
}
