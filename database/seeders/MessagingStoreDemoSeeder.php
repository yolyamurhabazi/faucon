<?php

namespace Database\Seeders;

use App\Models\Follow;
use App\Models\Product;
use App\Models\ProductCategory;
use App\Models\ProductMedia;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use App\Models\Translation\ProductCategoryTranslation;
use App\Models\Translation\ProductTranslation;
use App\User;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;

class MessagingStoreDemoSeeder extends Seeder
{
    public function run(): void
    {
        $learner = User::query()->where('email', 'user@gmail.com')->first();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->first();
        if (!$learner || !$teacher) return;

        DB::transaction(function () use ($learner, $teacher) {
            $this->seedRelationshipAndConversation($learner, $teacher);
            $this->seedBooks($teacher);
        });

        foreach (['en', 'fr'] as $locale) {
            Cache::forget("public_discovery_rail:{$locale}:store:guest");
            Cache::forget("public_discovery_rail:{$locale}:store:{$learner->id}");
            Cache::forget("public_discovery_rail:{$locale}:store:{$teacher->id}");
        }
    }

    private function seedRelationshipAndConversation(User $learner, User $teacher): void
    {
        DB::table('professional_connections')->updateOrInsert(
            ['requester_id' => $learner->id, 'addressee_id' => $teacher->id],
            ['status' => 'accepted', 'created_at' => now(), 'updated_at' => now()]
        );
        Follow::query()->updateOrCreate(
            ['follower' => $learner->id, 'user_id' => $teacher->id],
            ['status' => Follow::$accepted]
        );
        Follow::query()->updateOrCreate(
            ['follower' => $teacher->id, 'user_id' => $learner->id],
            ['status' => Follow::$accepted]
        );

        $conversation = ProfessionalConversation::query()->where('type', 'direct')
            ->whereHas('participants', fn ($query) => $query->where('users.id', $learner->id))
            ->whereHas('participants', fn ($query) => $query->where('users.id', $teacher->id))
            ->withCount('participants')->get()->firstWhere('participants_count', 2);

        if (!$conversation) {
            $conversation = ProfessionalConversation::query()->create([
                'type' => 'direct',
                'created_by' => $learner->id,
            ]);
        }

        $conversation->participants()->syncWithoutDetaching([
            $learner->id => ['role' => 'owner', 'joined_at' => now()],
            $teacher->id => ['role' => 'member', 'joined_at' => now()],
        ]);

        $messages = [
            [$teacher, 'Bonjour ! J’ai vu votre progression sur le parcours Python. Comment avance votre projet ?'],
            [$learner, 'Bonjour, merci ! Le tableau de bord fonctionne déjà et je finalise maintenant les graphiques.'],
            [$teacher, 'Excellent. Pensez à expliquer le problème résolu et pas seulement les technologies utilisées.'],
            [$learner, 'Bonne remarque. Je vais ajouter le contexte, les décisions prises et les résultats mesurables.'],
            [$teacher, 'Je peux relire la présentation demain et vous transmettre quelques suggestions.'],
            [$learner, 'Avec plaisir. Je vous enverrai la nouvelle version directement dans cette discussion.'],
            [$teacher, 'Parfait, à demain. Continuez comme ça !'],
        ];

        foreach ($messages as $index => [$sender, $body]) {
            ProfessionalMessage::query()->firstOrCreate(
                ['conversation_id' => $conversation->id, 'body' => $body],
                ['sender_id' => $sender->id, 'type' => 'text', 'created_at' => now()->subMinutes(42 - ($index * 6)), 'updated_at' => now()->subMinutes(42 - ($index * 6))]
            );
        }

        $conversation->participants()->updateExistingPivot($teacher->id, ['last_read_at' => now()]);
        $conversation->participants()->updateExistingPivot($learner->id, ['last_read_at' => now()->subMinutes(15)]);
        $conversation->touch();
    }

    private function seedBooks(User $creator): void
    {
        $categoryId = ProductCategoryTranslation::query()
            ->where('locale', 'en')->where('title', 'Books & Practical Guides')->value('product_category_id');
        $category = $categoryId ? ProductCategory::query()->find($categoryId) : null;
        if (!$category) {
            $category = ProductCategory::query()->create(['icon' => 'book-1', 'order' => 1]);
        }
        ProductCategoryTranslation::query()->updateOrCreate(
            ['product_category_id' => $category->id, 'locale' => 'en'],
            ['title' => 'Books & Practical Guides']
        );
        ProductCategoryTranslation::query()->updateOrCreate(
            ['product_category_id' => $category->id, 'locale' => 'fr'],
            ['title' => 'Livres et guides pratiques']
        );

        $books = [
            ['python-foundations-practical-book-demo', 1500, '/assets/admin/img/products/product-1.jpg',
                'Python Foundations: A Practical Guide', 'Fondations Python : guide pratique',
                'Learn Python through concrete exercises, mini-projects and professional examples.',
                'Apprenez Python avec des exercices concrets, des mini-projets et des exemples professionnels.'],
            ['professional-portfolio-impact-book-demo', 1200, '/assets/admin/img/products/product-2.jpg',
                'Build a Professional Portfolio with Impact', 'Construire un portfolio professionnel à impact',
                'A step-by-step guide to turn courses, skills and projects into credible professional evidence.',
                'Un guide pas à pas pour transformer cours, compétences et projets en preuves professionnelles crédibles.'],
            ['research-to-startup-book-demo', 1800, '/assets/admin/img/products/product-3.jpg',
                'From Research to Startup', 'De la recherche à la startup',
                'Methods, checklists and examples for converting research results into useful products.',
                'Méthodes, listes de contrôle et exemples pour transformer les résultats de recherche en produits utiles.'],
            ['distributed-team-leadership-book-demo', 1400, '/assets/admin/img/products/product-4.jpg',
                'Leading Distributed Teams', 'Diriger des équipes distribuées',
                'Practical rituals and tools for communication, trust and delivery in remote teams.',
                'Des rituels et outils pratiques pour la communication, la confiance et la livraison à distance.'],
        ];

        foreach ($books as [$slug, $price, $cover, $titleEn, $titleFr, $summaryEn, $summaryFr]) {
            $product = Product::query()->firstOrNew(['slug' => $slug]);
            $product->fill([
                'creator_id' => $creator->id,
                'type' => Product::$virtual,
                'category_id' => $category->id,
                'price' => $price,
                'unlimited_inventory' => true,
                'ordering' => true,
                'inventory' => null,
                'status' => Product::$active,
                'updated_at' => time(),
            ]);
            $product->created_at ??= time();
            $product->save();

            foreach ([
                'en' => [$titleEn, $summaryEn],
                'fr' => [$titleFr, $summaryFr],
            ] as $locale => [$title, $summary]) {
                ProductTranslation::query()->updateOrCreate(
                    ['product_id' => $product->id, 'locale' => $locale],
                    ['title' => $title, 'summary' => $summary, 'seo_description' => $summary, 'description' => '<p>'.e($summary).'</p>']
                );
            }

            ProductMedia::query()->updateOrCreate(
                ['product_id' => $product->id, 'type' => ProductMedia::$thumbnail],
                ['creator_id' => $creator->id, 'path' => $cover, 'order' => 1, 'created_at' => time()]
            );
        }
    }
}
