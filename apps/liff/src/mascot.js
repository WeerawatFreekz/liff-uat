// น้องตั๋ว: our coupon with a face, for the moments between coupons.
// Always beside words that say the same thing, so it is hidden from screen readers.

import chase from './mascot/chase.svg'; // nothing here yet: after a coupon with wings
import cheer from './mascot/cheer.svg'; // a coupon was claimed
import late from './mascot/late.svg'; // closed: its time is over
import offline from './mascot/offline.svg?inline'; // no connection, so it must come with the code
import search from './mascot/search.svg'; // looked, and found nothing
import used from './mascot/used.svg'; // a coupon was used

const PICTURES = { chase, cheer, late, offline, search, used };

export function mascot(name) {
  const img = document.createElement('img');
  img.className = 'mascot';
  img.src = PICTURES[name];
  img.alt = '';
  img.width = img.height = 128;
  return img;
}
