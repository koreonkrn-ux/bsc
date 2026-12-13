import org.bouncycastle.crypto.bls.BLS12_381BasicScheme;
import org.bouncycastle.crypto.bls.BLS12_381G2Point;
import org.bouncycastle.crypto.bls.BLS12_381ProofOfPossession;
import org.bouncycastle.crypto.bls.BLS12_381Serialization;
import org.bouncycastle.math.ec.ECPoint;
import org.bouncycastle.util.encoders.Hex;

/**
 * Reproducible independent PoP fixture generator using Bouncy Castle 1.85.1.
 * Test-vector generation only; never use this deterministic key outside tests.
 */
public final class KoreonBouncyCastlePoPVector {
    public static void main(String[] args) {
        byte[] ikm = new byte[32];
        for (int i = 0; i < ikm.length; i++) {
            ikm[i] = (byte)((i + 1) * 13); // Mirrors BC's ikm32(6) test fixture.
        }
        byte[] sk = BLS12_381BasicScheme.keyGenEncoded(ikm, new byte[0]);
        ECPoint pk = BLS12_381BasicScheme.skToPk(sk);
        BLS12_381G2Point pop = BLS12_381ProofOfPossession.popProve(sk);
        System.out.println("BC_VERSION=1.85.1");
        System.out.println("PUBLIC_KEY=" + Hex.toHexString(BLS12_381Serialization.compressG1(pk)));
        System.out.println("PROOF=" + Hex.toHexString(BLS12_381Serialization.compressG2(pop)));
    }
}
