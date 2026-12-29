import { cssVar } from '@lobehub/ui';
import { type CSSProperties, type SVGProps } from 'react';

import { spinnerSpinStyles } from '@/components/spinnerSpin';
import { ICON_SIZE } from '@/const/iconSize';
import { sx } from '@/styles/sx';

interface RingLoadingIconProps extends SVGProps<SVGSVGElement> {
  ringColor?: string;
  size?: number | string;
  style?: CSSProperties;
}

const RingLoadingIcon = ({
  ref,
  size = ICON_SIZE.md,
  className,
  style,
  ringColor = cssVar.colorBorder,
  ...rest
}: RingLoadingIconProps & { ref?: React.RefObject<SVGSVGElement | null> }) => {
  return (
    <svg
      color="currentColor"
      height={size}
      ref={ref}
      viewBox="0 0 1024 1024"
      width={size}
      xmlns="http://www.w3.org/2000/svg"
      {...sx(spinnerSpinStyles.spin, 'anticon', className, {
        flex: 'none',
        lineHeight: 1,
        ...style,
      })}
      {...rest}
    >
      <g fill="none">
        <circle cx="512" cy="512" fill="none" r="400" stroke={ringColor} strokeWidth="128" />
        <path
          d="M912 512C912 290.92 733.08 112 512 112"
          stroke="currentColor"
          strokeLinecap="round"
          strokeWidth="128"
        />
      </g>
    </svg>
  );
};

export default RingLoadingIcon;
