import type { SyntheticEvent } from 'react';
import noImage from './no-image.svg';

export { noImage };

// Shows the "no picture" image when a picture link does not load.
export function noImageOnError(e: SyntheticEvent<HTMLImageElement>) {
  const img = e.currentTarget;
  if (img.src !== noImage) img.src = noImage;
}
