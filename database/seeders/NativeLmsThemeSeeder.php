<?php

namespace Database\Seeders;

use App\Models\Landing;
use App\Models\LandingBuilderComponent;
use App\Models\LandingComponent;
use App\Models\Setting;
use App\Models\Theme;
use App\Models\ThemeColorFont;
use App\Models\ThemeHeaderFooter;
use App\Models\Translation\LandingComponentTranslation;
use App\Models\Translation\LandingTranslation;
use App\Models\Translation\SettingTranslation;
use App\Models\Translation\ThemeHeaderFooterTranslation;
use Illuminate\Database\Seeder;

class NativeLmsThemeSeeder extends Seeder
{
    public function run(): void
    {
        $locale = mb_strtolower(getDefaultLocale() ?: 'en');

        $this->ensureNativeBrandAssets();

        $header = ThemeHeaderFooter::query()->where('type', 'header')
            ->where('component_name', 'header_1')
            ->firstOrFail();

        ThemeHeaderFooterTranslation::query()->updateOrCreate([
            'theme_header_footer_id' => $header->id,
            'locale' => $locale,
        ], [
            'title' => 'FAUCON TECH header',
            'content' => json_encode($this->headerContent(), JSON_UNESCAPED_SLASHES),
        ]);

        $footer = ThemeHeaderFooter::query()->where('type', 'footer')
            ->where('component_name', 'footer_1')
            ->firstOrFail();

        ThemeHeaderFooterTranslation::query()->updateOrCreate([
            'theme_header_footer_id' => $footer->id,
            'locale' => $locale,
        ], [
            'title' => 'FAUCON TECH footer',
            'content' => json_encode($this->footerContent(), JSON_UNESCAPED_SLASHES),
        ]);

        $landing = Landing::query()->updateOrCreate([
            'url' => 'faucon-tech-home',
        ], [
            'preview_img' => '/store/landing_builder/landing_1/preview_img.jpg',
            'enable' => true,
            'created_at' => time(),
        ]);

        LandingTranslation::query()->updateOrCreate([
            'landing_id' => $landing->id,
            'locale' => $locale,
        ], [
            'title' => 'FAUCON TECH Home',
        ]);

        $components = [
            'two_columns_hero' => $this->heroContent(),
            'statistics' => $this->statisticsContent(),
            'instructors' => $this->instructorsContent(),
        ];

        $enabledComponentIds = [];

        foreach ($components as $order => $content) {
            $componentDefinition = LandingBuilderComponent::query()
                ->where('name', $order)
                ->firstOrFail();
            $enabledComponentIds[] = $componentDefinition->id;

            $landingComponent = LandingComponent::query()->updateOrCreate([
                'landing_id' => $landing->id,
                'component_id' => $componentDefinition->id,
            ], [
                'preview' => "/store/landing_builder/components_preview/{$order}.png",
                'enable' => true,
                'order' => count($enabledComponentIds),
            ]);

            LandingComponentTranslation::query()->updateOrCreate([
                'landing_component_id' => $landingComponent->id,
                'locale' => $locale,
            ], [
                'content' => json_encode($content, JSON_UNESCAPED_SLASHES),
            ]);
        }

        LandingComponent::query()
            ->where('landing_id', $landing->id)
            ->whereNotIn('component_id', $enabledComponentIds)
            ->delete();

        $font = ThemeColorFont::query()->updateOrCreate([
            'type' => 'font',
            'title' => 'Montserrat / Vazir',
        ], [
            'content' => json_encode([
                'main' => [
                    'regular' => '/assets/default/fonts/montserrat-regular.woff2',
                    'medium' => '/assets/default/fonts/montserrat-medium.woff2',
                    'bold' => '/assets/default/fonts/montserrat-bold.woff2',
                ],
                'rtl' => [
                    'regular' => '/assets/default/fonts/vazir/Vazir-Regular.woff2',
                    'medium' => '/assets/default/fonts/vazir/Vazir-Medium.woff2',
                    'bold' => '/assets/default/fonts/vazir/Vazir-Bold.woff2',
                ],
            ], JSON_UNESCAPED_SLASHES),
            'created_at' => time(),
        ]);

        $colors = ThemeColorFont::query()->updateOrCreate([
            'type' => 'color',
            'title' => 'FAUCON TECH Native',
        ], [
            'content' => json_encode($this->colorContent(), JSON_UNESCAPED_SLASHES),
            'created_at' => time(),
        ]);

        $theme = Theme::query()->where('is_default', true)->firstOrFail();
        $theme->update([
            'color_id' => $colors->id,
            'font_id' => $font->id,
            'header_id' => $header->id,
            'footer_id' => $footer->id,
            'home_landing_id' => $landing->id,
            'enable' => true,
        ]);
    }

    private function colorContent(): array
    {
        return [
            'light' => [
                'primary' => '#0170FF',
                'primary_saturated' => '#67A9FF',
                'secondary' => '#0E2145',
                'accent' => '#FF7043',
                'success' => '#43D477',
                'info' => '#7EB2FF',
                'warning' => '#FFA200',
                'danger' => '#F63C3C',
                'dark' => '#121F3E',
                'black' => '#000000',
                'white' => '#FFFFFF',
                'gray_100' => '#FAFCFF',
                'gray_200' => '#F0F4F9',
                'gray_300' => '#E9EDF3',
                'gray_400' => '#CDD5E2',
                'gray_500' => '#97A7BF',
                'gray' => '#F5F8F9',
                'section_bg' => '#EAF0F3',
            ],
            'dark' => [
                'primary' => '#4C9AFF',
                'primary_saturated' => '#82B7FF',
                'secondary' => '#10254C',
                'accent' => '#FF8A65',
                'success' => '#4ADE80',
                'info' => '#7DD3FC',
                'warning' => '#FBBF24',
                'danger' => '#FB7185',
                'dark' => '#F1F5F9',
                'black' => '#FFFFFF',
                'white' => '#18243D',
                'gray_100' => '#22304A',
                'gray_200' => '#293750',
                'gray_300' => '#35435B',
                'gray_400' => '#64748B',
                'gray_500' => '#94A3B8',
                'gray' => '#0F172A',
                'section_bg' => '#162238',
            ],
        ];
    }

    private function ensureNativeBrandAssets(): void
    {
        $setting = Setting::query()->where('name', 'general')->first();
        if (empty($setting)) {
            return;
        }

        $translation = SettingTranslation::query()->firstOrNew([
            'setting_id' => $setting->id,
            'locale' => Setting::$defaultSettingsLocale,
        ]);
        $values = !empty($translation->value) ? json_decode($translation->value, true) : [];
        $values['site_name'] = $values['site_name'] ?? 'FAUCON TECH';
        $values['fav_icon'] = $values['fav_icon'] ?? '/assets/brand/faucon-tech-favicon.png';
        $values['logo'] = $values['logo'] ?? '/assets/brand/faucon-tech-logo.png';
        $values['dark_mode_logo'] = $values['dark_mode_logo'] ?? '/assets/brand/faucon-tech-logo-white.png';
        $values['footer_logo'] = $values['footer_logo'] ?? '/assets/brand/faucon-tech-logo-white.png';
        $values['brand_mark'] = $values['brand_mark'] ?? '/assets/brand/faucon-tech-mark.png';
        $values['brand_mark_dark'] = $values['brand_mark_dark'] ?? '/assets/brand/faucon-tech-mark-white.png';
        $translation->value = json_encode($values, JSON_UNESCAPED_SLASHES);
        $translation->save();

        cache()->forget('settings.general');
    }

    private function headerContent(): array
    {
        return [
            'top_navbar' => [
                'show_color_mode' => 'on',
                'phone' => '+1 302 555 0107',
                'email' => 'admin@example.com',
                'link_1' => ['title' => 'Login', 'url' => '/login'],
                'link_2' => ['title' => 'Register', 'url' => '/register'],
            ],
            'specific_links' => [
                ['title' => 'Home', 'url' => '/'],
                ['title' => 'Courses', 'url' => '/classes'],
                ['title' => 'Instructors', 'url' => '/instructors'],
                ['title' => 'Blog', 'url' => '/blog'],
                ['title' => 'Forums', 'url' => '/forums'],
            ],
            'specific_buttons' => [
                ['user_role' => 'for_guest', 'title' => 'Start Learning', 'url' => '/register', 'icon' => 'book-1'],
            ],
        ];
    }

    private function heroContent(): array
    {
        $base = '/store/landing_builder/landing_1/1';

        return [
            'background' => "{$base}/hero_background_xfq.svg",
            'upper_cta' => [
                'badge_text' => 'New',
                'main_text' => 'Our Design Course Released',
                'icon' => 'magic-star',
                'url' => '/classes',
            ],
            'main_content' => [
                'title_line_1' => 'Learn',
                'highlight_words' => ['Design', 'Development', 'Business'],
                'title_line_2' => 'and Build Your Expertise',
                'description' => 'Gain practical, real-world knowledge from expert instructors and develop the skills you need to reach your goals.',
                'primary_button' => ['label' => 'Explore Courses', 'url' => '/classes', 'icon' => 'book'],
                'secondary_button' => ['label' => 'Book a Meeting', 'url' => '/instructors', 'icon' => 'calendar-2'],
            ],
            'students_widget' => [
                'title' => 'Loved by learners worldwide',
                'url' => '/classes',
            ],
            'students_widget_avatars' => [
                "{$base}/ZNzOr_Group_2038.png",
                "{$base}/MB7pW_Group_2039.png",
                "{$base}/boqCl_Group_2044.png",
                "{$base}/U70f5_Group_2045.png",
                "{$base}/5bLDZ_Group_2046.png",
            ],
            'image_content' => [
                'type' => 'image',
                'image' => "{$base}/hero_image_Tz0.jpg",
                'overlay_image' => "{$base}/hero_overlay_FMv.png",
                'spinning_image' => "{$base}/revolverimage_Fdv.svg",
            ],
        ];
    }

    private function statisticsContent(): array
    {
        return [
            'background_color' => 'secondary',
            'background' => '/store/landing_builder/landing_1/2/stats_bg_HDU.svg',
            'statistics' => [
                ['title' => 'Skilled Instructors', 'icon' => 'teacher', 'data_type' => 'semi_real', 'data_source' => 'number_of_instructors', 'start_from' => 256],
                ['title' => 'Happy Students', 'icon' => 'people', 'data_type' => 'semi_real', 'data_source' => 'number_of_students', 'start_from' => 507],
                ['title' => 'Professional Courses', 'icon' => 'book-1', 'data_type' => 'semi_real', 'data_source' => 'number_of_courses', 'start_from' => 29],
                ['title' => 'Official Organizations', 'icon' => 'building', 'data_type' => 'semi_real', 'data_source' => 'number_of_organizations', 'start_from' => 5],
            ],
        ];
    }

    private function instructorsContent(): array
    {
        return [
            'main_content' => [
                'pre_title' => 'Instructors',
                'title' => 'Expert Instructors',
                'description' => 'Learn directly from experienced professionals and grow with practical guidance.',
                'button' => ['label' => 'All Instructors', 'url' => '/instructors', 'icon' => 'people'],
            ],
            'specific_instructors' => [
                ['instructor_id' => 3],
            ],
            'cta_section' => [
                'icon' => 'teacher',
                'title_bold_text' => 'Share your expertise.',
                'title_regular_text' => 'Teach learners from around the world.',
                'description' => 'Create your instructor account and publish your first course.',
            ],
        ];
    }

    private function footerContent(): array
    {
        return [
            'background_color' => 'secondary',
            'newsletter' => [
                'enable' => 'on',
                'title' => 'Subscribe to Our Newsletter',
                'subtitle' => 'Get learning resources and platform news in your inbox.',
                'button_text' => 'Join',
            ],
            'cta' => [
                'pre_title' => "Let's get started now!",
                'title' => 'Take the First Step Towards Mastery!',
                'button' => ['label' => 'Enroll in Courses', 'url' => '/classes', 'icon' => 'book'],
            ],
            'links_1_section_title' => 'Additional Links',
            'specific_links' => [
                ['title' => 'Login', 'url' => '/login'],
                ['title' => 'Register', 'url' => '/register'],
                ['title' => 'Contact', 'url' => '/contact'],
                ['title' => 'Certificate Validation', 'url' => '/certificate_validation'],
            ],
            'links_2_section_title' => 'Platform',
            'specific_links_2' => [
                ['title' => 'Courses', 'url' => '/classes'],
                ['title' => 'Instructors', 'url' => '/instructors'],
                ['title' => 'Blog', 'url' => '/blog'],
                ['title' => 'Forums', 'url' => '/forums'],
            ],
            'contact' => [
                'section_title' => 'Contact Us',
                'address' => 'FAUCON TECH Learning Center',
                'phone' => '+1 302 555 0107',
                'email' => 'admin@example.com',
            ],
            'copyright_text' => '© '.date('Y').' FAUCON TECH. All rights reserved.',
        ];
    }
}
