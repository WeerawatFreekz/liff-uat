// openPicture reads a picture from the phone, the right way up. As a data:
// address on purpose: the page's Content-Security-Policy has no blob:, so
// createObjectURL works on a developer's machine and nowhere else.
export async function openPicture(file) {
  const im = new Image();
  im.src = await new Promise((ok, no) => {
    const r = new FileReader();
    r.onload = () => ok(r.result);
    r.onerror = () => no(r.error);
    r.readAsDataURL(file);
  });
  await im.decode();
  if (!im.naturalWidth || !im.naturalHeight) throw new Error('empty picture');
  return im;
}
