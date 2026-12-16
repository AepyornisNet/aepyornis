package service

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/dadrus/httpsig"
	vocab "github.com/go-ap/activitypub"
)

type activityPubRequestKeyResolver struct {
	profileRepo repository.Profile
	actor       *vocab.Actor
}

func (r *activityPubRequestKeyResolver) ResolveKey(ctx context.Context, info httpsig.SignatureInfo) (httpsig.KeyInfo, error) {
	keyID, _ := info.Parameters.KeyID()
	actorIRI, err := actorIRIFromKeyID(keyID)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}

	profile, err := r.findRemoteProfile(ctx, actorIRI)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}

	if profile != nil && strings.TrimSpace(profile.PublicKey) != "" {
		key, err := toHTTPsigKey(profile.PublicKey)
		if err != nil {
			return httpsig.KeyInfo{}, err
		}
		r.actor = actorFromProfile(profile)
		return httpsig.KeyInfo{Key: key}, nil
	}

	actor, err := aputil.LoadRemoteActor(ctx, actorIRI)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}

	publicKeyPEM := strings.TrimSpace(actor.PublicKey.PublicKeyPem)
	if publicKeyPEM == "" {
		return httpsig.KeyInfo{}, errors.New("remote actor public key is empty")
	}

	remoteProfile, err := aputil.RemoteProfileFromActor(actor)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}
	remoteProfile.PublicKey = publicKeyPEM

	if r.profileRepo != nil {
		if _, err := r.profileRepo.UpsertRemote(ctx, remoteProfile); err != nil {
			return httpsig.KeyInfo{}, err
		}
	}

	key, err := toHTTPsigKey(publicKeyPEM)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}
	r.actor = actor

	return httpsig.KeyInfo{Key: key}, nil
}

func (r *activityPubRequestKeyResolver) Actor() *vocab.Actor {
	return r.actor
}

func (r *activityPubRequestKeyResolver) findRemoteProfile(ctx context.Context, actorIRI string) (*model.Profile, error) {
	if r.profileRepo == nil {
		return nil, nil
	}

	profile, err := r.profileRepo.GetByURL(ctx, actorIRI)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return profile, nil
}

func actorIRIFromKeyID(keyID string) (string, error) {
	trimmed := strings.TrimSpace(keyID)
	if trimmed == "" {
		return "", errors.New("signature key id is empty")
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}

	parsed.Fragment = ""
	actorIRI := strings.TrimSpace(parsed.String())
	if actorIRI == "" {
		return "", errors.New("invalid signature key id")
	}

	return actorIRI, nil
}

func actorFromProfile(profile *model.Profile) *vocab.Actor {
	if profile == nil {
		return nil
	}

	actorIRI := strings.TrimSpace(profile.ActorURL())
	if actorIRI == "" {
		return nil
	}

	actor := &vocab.Actor{ID: vocab.ID(actorIRI)}
	if profile.PublicKey != "" {
		actor.PublicKey = vocab.PublicKey{
			ID:           vocab.ID(actorIRI + "#main-key"),
			Owner:        vocab.IRI(actorIRI),
			PublicKeyPem: profile.PublicKey,
		}
	}

	return actor
}

func toHTTPsigKey(publicKeyPEM string) (httpsig.Key, error) {
	pubKey, alg, err := parsePublicKeyAndAlgorithm(publicKeyPEM)
	if err != nil {
		return httpsig.Key{}, err
	}

	return httpsig.Key{
		Algorithm: alg,
		Material:  pubKey,
	}, nil
}

func parsePublicKey(publicKeyPEM string) (crypto.PublicKey, error) {
	blk, _ := pem.Decode([]byte(publicKeyPEM))
	if blk == nil {
		return nil, errors.New("unable to decode PEM payload for public key")
	}

	if pubAny, err := x509.ParsePKIXPublicKey(blk.Bytes); err == nil && pubAny != nil {
		return pubAny, nil
	}

	if pub, err := x509.ParsePKCS1PublicKey(blk.Bytes); err == nil && pub != nil {
		return pub, nil
	}

	return nil, errors.New("invalid public key pem")
}

func parsePublicKeyAndAlgorithm(publicKeyPEM string) (crypto.PublicKey, httpsig.SignatureAlgorithm, error) {
	pkey, err := parsePublicKey(publicKeyPEM)
	if err != nil {
		return nil, "", fmt.Errorf("could not parse public key: %w", err)
	}

	var key crypto.PublicKey
	var alg httpsig.SignatureAlgorithm
	switch pk := pkey.(type) {
	case *rsa.PublicKey:
		switch pk.Size() {
		case 128, 256:
			alg = httpsig.RsaPkcs1v15Sha256
		case 384:
			alg = httpsig.RsaPkcs1v15Sha384
		case 512:
			alg = httpsig.RsaPkcs1v15Sha512
		}
		key = pk
	case *ecdsa.PublicKey:
		if p := pk.Params(); p != nil {
			switch p.BitSize {
			case 128, 256:
				alg = httpsig.EcdsaP256Sha256
			case 384:
				alg = httpsig.EcdsaP384Sha384
			case 512:
				alg = httpsig.EcdsaP521Sha512
			}
		}
		key = pk
	case ed25519.PublicKey:
		alg = httpsig.Ed25519
		key = pk
	}
	return key, alg, nil
}
