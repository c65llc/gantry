import React from 'react';
/** Synthetic button for integration protocol verification. */
export function Button({ label = 'Continue', disabled = false, size = 'medium', count = 1, onClick }: { /** Visible label. */ label?: string; disabled?: boolean; size?: 'small' | 'medium'; count?: number; onClick?: () => void }) { return <button disabled={disabled} data-size={size} data-count={count} onClick={onClick}>{label}</button>; }
