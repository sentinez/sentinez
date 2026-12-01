/** text without its accents: the Latin letters become ASCII */
export const asciiOf = (text: string) =>
  text
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    // not decomposed by NFD
    .replace(/đ/g, 'd')
    .replace(/Đ/g, 'D');
