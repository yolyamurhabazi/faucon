<?php

namespace App\Console\Commands;

use App\Services\Email\TransactionalEmailService;
use Illuminate\Console\Command;

class SendTransactionalEmailPreview extends Command
{
    protected $signature = 'mail:preview
        {email : Adresse destinataire de la prévisualisation}
        {--type=project : project, job, research, startup ou support}';

    protected $description = 'Envoie un aperçu réel du modèle transactionnel enrichi';

    public function handle(TransactionalEmailService $emails): int
    {
        $email = trim((string) $this->argument('email'));
        $type = mb_strtolower(trim((string) $this->option('type')));
        $payload = $this->payload($type);

        if (!filter_var($email, FILTER_VALIDATE_EMAIL)) {
            $this->error('Adresse e-mail invalide.');
            return self::INVALID;
        }

        if (!$payload) {
            $this->error('Type invalide. Valeurs : project, job, research, startup, support.');
            return self::INVALID;
        }

        if (!$emails->sendToAddress($email, $payload, 'Emmanuel Aubin', 'fr')) {
            $this->error('Le transport e-mail a refusé ou interrompu l’envoi. Consultez storage/logs.');
            return self::FAILURE;
        }

        $this->info("Aperçu {$type} accepté par le transport e-mail pour {$email}.");
        return self::SUCCESS;
    }

    private function payload(string $type): ?array
    {
        $common = [
            'content_image' => [
                'source' => '/assets/brand/faucon-tech-logo.png',
                'alt' => 'FAUCON TECH',
            ],
        ];

        return match ($type) {
            'project' => $common + [
                'title' => 'Aperçu FAUCON TECH — nouveau projet publié',
                'message' => 'Un projet correspondant à vos intérêts vient d’être publié. Consultez son objectif, ses compétences et les possibilités de collaboration.',
                'category' => 'project',
                'content_badge' => 'Nouveau projet',
                'content_icon' => '◆',
                'content_title' => 'Campus solaire communautaire',
                'content_summary' => 'Une plateforme qui relie les apprenants, les ingénieurs et les startups afin de déployer des solutions énergétiques locales et mesurables.',
                'content_meta' => [
                    'Porteur' => 'FAUCON TECH',
                    'Domaine' => 'Énergie et éducation',
                    'Collaboration' => 'Ouverte',
                    'Compétences' => 'Laravel, gestion de projet, énergie solaire',
                ],
                'action_label' => 'Voir le projet',
                'action_url' => url('/projects'),
            ],
            'job' => $common + [
                'title' => 'Aperçu FAUCON TECH — nouvelle offre d’emploi',
                'message' => 'Une offre compatible avec votre profil et vos compétences vient d’être publiée.',
                'category' => 'career',
                'content_badge' => 'Nouvelle opportunité',
                'content_icon' => 'J',
                'content_title' => 'Ingénieur Laravel senior',
                'content_summary' => 'Concevoir des services fiables pour une plateforme éducative à fort impact.',
                'content_meta' => ['Organisation' => 'FAUCON TECH', 'Modalité' => 'À distance', 'Contrat' => 'Temps plein'],
                'action_label' => 'Voir l’offre',
                'action_url' => url('/jobs'),
            ],
            'research' => $common + [
                'title' => 'Aperçu FAUCON TECH — nouvelle publication scientifique',
                'message' => 'Une nouvelle publication correspond aux domaines de recherche que vous suivez.',
                'category' => 'research',
                'content_badge' => 'Nouvelle recherche',
                'content_icon' => 'R',
                'content_title' => 'Apprentissage explicable et employabilité',
                'content_summary' => 'Une étude documentée sur le passage de la formation à un résultat professionnel vérifiable.',
                'content_meta' => ['Type' => 'Article scientifique', 'Langue' => 'FR', 'Accès' => 'Public'],
                'action_label' => 'Lire la publication',
                'action_url' => url('/research'),
            ],
            'startup' => $common + [
                'title' => 'Aperçu FAUCON TECH — nouvelle startup',
                'message' => 'Une startup vient de rejoindre l’écosystème et présente ses activités et opportunités.',
                'category' => 'startup',
                'content_badge' => 'Nouvelle startup',
                'content_icon' => '▲',
                'content_title' => 'Faucon Energy Lab',
                'content_summary' => 'Une initiative CleanTech qui accélère les solutions énergétiques africaines.',
                'content_meta' => ['Secteur' => 'CleanTech', 'Stade' => 'MVP', 'Pays' => 'RDC'],
                'action_label' => 'Découvrir la startup',
                'action_url' => url('/startups'),
            ],
            'support' => $common + [
                'title' => 'Aperçu FAUCON TECH — réponse du support',
                'message' => 'Notre équipe a répondu à votre demande. Le fichier associé est joint à cet e-mail et l’image est également visible dans le message.',
                'category' => 'support',
                'content_badge' => 'Ticket support',
                'content_icon' => 'S',
                'content_title' => 'Diagnostic de votre demande',
                'content_summary' => 'La configuration Brevo est opérationnelle. Vous pouvez ouvrir la pièce jointe contrôlée et poursuivre la conversation depuis votre espace.',
                'content_meta' => ['Ticket' => '#EMAIL-TEST', 'Statut' => 'Réponse disponible'],
                'attachments' => [[
                    'path' => public_path('assets/brand/faucon-tech-logo.png'),
                    'name' => 'FAUCON-TECH-apercu.png',
                ]],
                'action_label' => 'Ouvrir le support',
                'action_url' => url('/panel/support'),
            ],
            default => null,
        };
    }
}
