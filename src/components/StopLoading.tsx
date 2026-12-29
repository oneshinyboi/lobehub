import { type IconType } from '@lobehub/icons';
import { cssVar, cx } from '@lobehub/ui';

import { spinnerSpinStyles } from '@/components/spinnerSpin';
import { sx } from '@/styles/sx';

const StopLoadingIcon: IconType = (({
  ref,
  size = 16,
  className,
  style,
  color,
  fill,
  fillOpacity,
  fillRule,
  focusable,
  height,
  strokeWidth,
  width,
  ...rest
}) => {
  const iconWidth = width ?? size;
  const iconHeight = height ?? size;
  const presentationProps = { fill, fillOpacity, fillRule, focusable, strokeWidth };

  return (
    <span
      className={cx('anticon', className)}
      style={{
        color: color ?? 'currentColor',
        display: 'inline-block',
        flex: 'none',
        height: iconHeight,
        lineHeight: 1,
        position: 'relative',
        width: iconWidth,
        ...style,
      }}
    >
      <svg
        {...presentationProps}
        height="100%"
        style={{ display: 'block', inset: 0, position: 'absolute' }}
        viewBox="0 0 1024 1024"
        width="100%"
        xmlns="http://www.w3.org/2000/svg"
      >
        <g fill="none">
          <rect fill="currentColor" height="252" rx="24" ry="24" width="252" x="386" y="386" />
        </g>
      </svg>
      <svg
        {...presentationProps}
        height="100%"
        ref={ref}
        viewBox="0 0 1024 1024"
        width="100%"
        xmlns="http://www.w3.org/2000/svg"
        {...rest}
        {...sx(spinnerSpinStyles.spin, { display: 'block' })}
      >
        <g fill="none">
          <circle
            cx="512"
            cy="512"
            fill="none"
            r="426"
            stroke={cssVar.colorBorder}
            strokeWidth="72"
          />
          <path
            d="M938.667 512C938.667 276.359 747.64 85.333 512 85.333"
            stroke="currentColor"
            strokeLinecap="round"
            strokeWidth="73"
          />
        </g>
      </svg>
    </span>
  );
}) as IconType;
export default StopLoadingIcon;
