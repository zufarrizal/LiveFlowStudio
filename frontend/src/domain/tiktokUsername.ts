export const normalizeTikTokUsername = (value: string): string => value.trim().replace(/^@+/, '').toLowerCase();

export const isValidTikTokUsername = (value: string): boolean => /^[a-z0-9._]{2,24}$/.test(normalizeTikTokUsername(value));
