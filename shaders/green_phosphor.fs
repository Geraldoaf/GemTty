#version 330

// Monitor fósforo verde clássico (#33FF66) com brilho suave e scanlines finas.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 texel = 1.0 / max(u_resolution, vec2(1.0));

    float lum = dot(base.rgb, vec3(0.299, 0.587, 0.114));

    float glowLum = 0.0;
    glowLum += dot(texture(texture0, fragTexCoord + vec2(texel.x * 1.6, 0.0)).rgb, vec3(0.299, 0.587, 0.114));
    glowLum += dot(texture(texture0, fragTexCoord - vec2(texel.x * 1.6, 0.0)).rgb, vec3(0.299, 0.587, 0.114));
    glowLum += dot(texture(texture0, fragTexCoord + vec2(0.0, texel.y * 1.6)).rgb, vec3(0.299, 0.587, 0.114));
    glowLum += dot(texture(texture0, fragTexCoord - vec2(0.0, texel.y * 1.6)).rgb, vec3(0.299, 0.587, 0.114));
    glowLum *= 0.25;

    vec3 bgTint = vec3(0.02, 0.06, 0.03);
    vec3 phosphor = vec3(0.22, 1.0, 0.44);

    float intensity = max(lum - 0.07, 0.0) * 1.18;
    float halo = max(glowLum - 0.15, 0.0) * 0.42;
    vec3 color = bgTint + phosphor * (intensity + halo);

    float scan = 0.93 + 0.07 * sin(fragTexCoord.y * u_resolution.y * 3.14159265);
    vec2 c = fragTexCoord * 2.0 - 1.0;
    float vig = clamp(1.0 - dot(c, c) * 0.16, 0.70, 1.0);
    color *= scan * vig;

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
