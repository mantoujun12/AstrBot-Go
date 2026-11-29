//! Running-state badge compositing for the tray icon.
//!
//! The badge is drawn directly on the base icon's RGBA pixels: a green disc
//! in the bottom-right corner carrying the running count (a "+" past 9), so
//! no extra asset files or image crates are needed. Callers keep the base
//! icon pristine and composite from it on every state change.

use tauri::image::Image;

/// Icon variant selected from the number of running instances.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub(crate) enum TrayIconState {
    /// Nothing running: the base icon is used unchanged.
    #[default]
    Idle,
    /// At least one instance is running. The count is capped at 10, which
    /// renders as "+".
    Running(u8),
}

/// Select the icon variant for a running-instance count.
pub(crate) fn icon_state(running: usize) -> TrayIconState {
    if running == 0 {
        TrayIconState::Idle
    } else {
        TrayIconState::Running(running.min(10) as u8)
    }
}

/// Render the icon for `state` on top of `base`. Returns `None` when the
/// state needs no badge, so the caller can keep using the base icon.
pub(crate) fn compose(base: &Image<'_>, state: TrayIconState) -> Option<Image<'static>> {
    let TrayIconState::Running(count) = state else {
        return None;
    };
    let width = base.width();
    let height = base.height();
    let mut rgba = base.rgba().to_vec();
    draw_badge(&mut rgba, width, height, count);
    Some(Image::new_owned(rgba, width, height))
}

/// Badge green, matching the light theme's success color; readable on both
/// light and dark taskbars.
const BADGE_COLOR: [u8; 3] = [0x00, 0xA8, 0x50];
const DIGIT_COLOR: [u8; 3] = [0xFF, 0xFF, 0xFF];

/// A circle in image coordinates, shared by the badge layers.
struct Disc {
    center_x: f64,
    center_y: f64,
    radius: f64,
}

fn draw_badge(rgba: &mut [u8], width: u32, height: u32, count: u8) {
    let side = width.min(height) as f64;
    let badge = Disc {
        radius: side * 0.22,
        center_x: width as f64 - side * 0.22 - side * 0.02,
        center_y: height as f64 - side * 0.22 - side * 0.02,
    };

    // A translucent dark halo separates the badge from busy icon art.
    let halo = Disc {
        center_x: badge.center_x,
        center_y: badge.center_y,
        radius: badge.radius * 1.18,
    };
    blend_disc(rgba, width, height, &halo, [0x00, 0x00, 0x00], 0.35);
    blend_disc(rgba, width, height, &badge, BADGE_COLOR, 1.0);
    draw_count(rgba, width, height, &badge, count);
}

/// Source-over blend a filled disc with a one-pixel smooth edge.
#[allow(clippy::cast_possible_truncation, clippy::cast_sign_loss)]
fn blend_disc(rgba: &mut [u8], width: u32, height: u32, disc: &Disc, color: [u8; 3], alpha: f64) {
    let x0 = (disc.center_x - disc.radius - 1.0).floor().max(0.0) as u32;
    let x1 = (disc.center_x + disc.radius + 1.0).ceil().min(width as f64) as u32;
    let y0 = (disc.center_y - disc.radius - 1.0).floor().max(0.0) as u32;
    let y1 = (disc.center_y + disc.radius + 1.0)
        .ceil()
        .min(height as f64) as u32;

    for y in y0..y1 {
        for x in x0..x1 {
            let dx = f64::from(x) + 0.5 - disc.center_x;
            let dy = f64::from(y) + 0.5 - disc.center_y;
            let coverage = (disc.radius + 0.5 - dx.hypot(dy)).clamp(0.0, 1.0);
            if coverage <= 0.0 {
                continue;
            }
            let a = coverage * alpha;
            let index = ((y * width + x) * 4) as usize;
            let base_alpha = f64::from(rgba[index + 3]) / 255.0;
            let out_alpha = a + base_alpha * (1.0 - a);
            if out_alpha <= 0.0 {
                continue;
            }
            for (channel, value) in color.iter().enumerate() {
                let blended = (f64::from(*value) * a
                    + f64::from(rgba[index + channel]) * base_alpha * (1.0 - a))
                    / out_alpha;
                rgba[index + channel] = blended.round().clamp(0.0, 255.0) as u8;
            }
            rgba[index + 3] = (out_alpha * 255.0).round().clamp(0.0, 255.0) as u8;
        }
    }
}

/// 3x5 bitmap glyphs for the badge count: digits 0-9 plus "+". Index 10 is
/// the "+" used once the running count reaches two digits.
const GLYPHS: [[u8; 5]; 11] = [
    [0b111, 0b101, 0b101, 0b101, 0b111],
    [0b010, 0b110, 0b010, 0b010, 0b111],
    [0b111, 0b001, 0b111, 0b100, 0b111],
    [0b111, 0b001, 0b111, 0b001, 0b111],
    [0b101, 0b101, 0b111, 0b001, 0b001],
    [0b111, 0b100, 0b111, 0b001, 0b111],
    [0b111, 0b100, 0b111, 0b101, 0b111],
    [0b111, 0b001, 0b001, 0b010, 0b010],
    [0b111, 0b101, 0b111, 0b101, 0b111],
    [0b111, 0b101, 0b111, 0b001, 0b111],
    [0b000, 0b010, 0b111, 0b010, 0b000],
];

fn draw_count(rgba: &mut [u8], width: u32, height: u32, badge: &Disc, count: u8) {
    let glyph = GLYPHS[usize::from(count.min(10))];
    // Scale the 5-row glyph to roughly 55% of the badge diameter.
    let scale = ((badge.radius * 2.0 * 0.55) / 5.0).max(1.0);
    let origin_x = badge.center_x - 3.0 * scale / 2.0;
    let origin_y = badge.center_y - 5.0 * scale / 2.0;

    for (row, bits) in glyph.iter().enumerate() {
        for col in 0..3u32 {
            if (*bits & (0b100u8 >> col)) == 0 {
                continue;
            }
            fill_block(
                rgba,
                width,
                height,
                origin_x + f64::from(col) * scale,
                origin_y + row as f64 * scale,
                scale,
            );
        }
    }
}

/// Paint one glyph cell as an opaque square, clamped to the image bounds.
#[allow(clippy::cast_possible_truncation, clippy::cast_sign_loss)]
fn fill_block(rgba: &mut [u8], width: u32, height: u32, x: f64, y: f64, size: f64) {
    let x0 = x.round().clamp(0.0, f64::from(width)) as u32;
    let y0 = y.round().clamp(0.0, f64::from(height)) as u32;
    let x1 = (x + size).round().clamp(0.0, f64::from(width)) as u32;
    let y1 = (y + size).round().clamp(0.0, f64::from(height)) as u32;

    for py in y0..y1 {
        for px in x0..x1 {
            let index = ((py * width + px) * 4) as usize;
            rgba[index] = DIGIT_COLOR[0];
            rgba[index + 1] = DIGIT_COLOR[1];
            rgba[index + 2] = DIGIT_COLOR[2];
            rgba[index + 3] = 0xFF;
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn icon_state_selects_the_variant_from_the_running_count() {
        assert_eq!(icon_state(0), TrayIconState::Idle);
        assert_eq!(icon_state(1), TrayIconState::Running(1));
        assert_eq!(icon_state(9), TrayIconState::Running(9));
        // Two digits collapse into the "+" badge.
        assert_eq!(icon_state(10), TrayIconState::Running(10));
        assert_eq!(icon_state(500), TrayIconState::Running(10));
    }

    #[test]
    fn compose_keeps_idle_untouched_and_badges_the_corner() {
        let base = Image::new_owned(vec![0u8; 32 * 32 * 4], 32, 32);
        assert!(compose(&base, TrayIconState::Idle).is_none());

        let Some(badged) = compose(&base, TrayIconState::Running(3)) else {
            unreachable!("a running state always produces a badge image");
        };
        assert_eq!(badged.width(), 32);
        assert_eq!(badged.height(), 32);

        let rgba = badged.rgba();
        // The badge lives in the bottom-right quadrant: some pixel there must
        // be opaque badge green.
        let mut found_green = false;
        for y in 16..32 {
            for x in 16..32 {
                let index = ((y * 32 + x) * 4) as usize;
                if rgba[index + 3] == 0xFF
                    && rgba[index] == BADGE_COLOR[0]
                    && rgba[index + 1] == BADGE_COLOR[1]
                    && rgba[index + 2] == BADGE_COLOR[2]
                {
                    found_green = true;
                }
            }
        }
        assert!(found_green, "badge green pixel missing");

        // The top-left corner is far from the badge and must stay untouched.
        assert!(rgba[..16 * 4].iter().all(|value| *value == 0));
    }
}
