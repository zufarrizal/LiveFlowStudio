export function telegramBotURL(botUsername: string): string {
  const bot = botUsername.trim().replace(/^@/, '');
  if (!/^[A-Za-z0-9_]{5,32}$/.test(bot)) return '';
  return `https://t.me/${bot}`;
}

export function telegramProductURL(botUsername: string, productId: number): string {
  const botURL = telegramBotURL(botUsername);
  if (!botURL || !Number.isSafeInteger(productId) || productId < 1) return '';
  return `${botURL}?start=product_${productId}`;
}
